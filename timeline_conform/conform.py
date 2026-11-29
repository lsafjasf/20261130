"""Conform timeline metadata frame by frame without baking it into pixels."""

from __future__ import annotations

import math
from dataclasses import dataclass
from enum import Enum
from typing import Any, Iterable

from .errors import (
    ConformIssue,
    FlatRenderRefused,
    InputValidationError,
    UnsupportedEffectError,
)
from .geometry import (
    EPSILON,
    Affine,
    Overflow,
    Rect,
    overflow_against_rect,
    transform_rect,
)
from .model import Clip, Effect, Layer, Timeline, parse_timeline

PRECISION = 6


class RenderProfile(str, Enum):
    LAYERED = "layered"
    FLAT = "flat"
    PROCEDURAL = "procedural"


@dataclass(frozen=True)
class EffectRule:
    flat: bool
    layered: bool
    procedural: bool


# Unknown effect kinds are rejected. Known procedural effects can only be
# passed through to a renderer that explicitly accepts them.
EFFECT_RULES: dict[str, EffectRule] = {
    "opacity": EffectRule(flat=True, layered=True, procedural=True),
    "drop_shadow": EffectRule(flat=True, layered=True, procedural=True),
    "stroke": EffectRule(flat=True, layered=True, procedural=True),
    "glow": EffectRule(flat=True, layered=True, procedural=True),
    "blur": EffectRule(flat=True, layered=True, procedural=True),
    "mesh_warp": EffectRule(flat=False, layered=False, procedural=True),
    "text_on_path": EffectRule(flat=False, layered=False, procedural=True),
    "per_glyph_transform": EffectRule(flat=False, layered=False, procedural=True),
    "animated_mask": EffectRule(flat=False, layered=False, procedural=True),
    "particle_trail": EffectRule(flat=False, layered=False, procedural=True),
}


@dataclass(frozen=True)
class Violation:
    code: str
    frame: int
    clip_id: str
    layer_id: str
    region: int
    drift: bool
    overflow: Overflow
    safe_area: Rect
    text_quad: tuple[tuple[float, float], ...]

    @property
    def sort_key(self) -> tuple[Any, ...]:
        return (
            self.clip_id,
            self.layer_id,
            self.code,
            self.region,
            self.frame,
        )


@dataclass(frozen=True)
class ConformResult:
    document: dict[str, Any]
    violations: tuple[Violation, ...]
    drift_clips: tuple[str, ...]

    @property
    def ok(self) -> bool:
        return not self.violations

    def to_dict(self) -> dict[str, Any]:
        return self.document


def _rounded(value: float) -> float:
    value = round(value, PRECISION)
    return 0.0 if value == 0 else value


def _rect(rect: Rect, digits: int | None = PRECISION) -> list[float]:
    return rect.as_list(digits)


def _matrix(matrix: Affine, digits: int | None = PRECISION) -> list[float]:
    return matrix.as_list(digits)


def _point(point: tuple[float, float]) -> list[float]:
    return [_rounded(point[0]), _rounded(point[1])]


def _profile(value: RenderProfile | str) -> RenderProfile:
    try:
        return value if isinstance(value, RenderProfile) else RenderProfile(value)
    except ValueError as error:
        choices = ", ".join(item.value for item in RenderProfile)
        raise InputValidationError(
            f"unsupported render profile; choose one of: {choices}"
        ) from error


def _output_dimension(value: int | float, name: str) -> int:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise InputValidationError(f"output {name} must be a positive integer")
    number = float(value)
    if not math.isfinite(number) or not number.is_integer() or number <= 0:
        raise InputValidationError(f"output {name} must be a positive integer")
    return int(number)


def _output_rate(value: int | float) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        raise InputValidationError("output fps must be a positive finite number")
    number = float(value)
    if not math.isfinite(number) or number <= 0:
        raise InputValidationError("output fps must be a positive finite number")
    return number


def _effect_issue(
    effect: Effect,
    clip: Clip,
    layer: Layer,
    profile: RenderProfile,
) -> ConformIssue | None:
    rule = EFFECT_RULES.get(effect.kind)
    if rule is None:
        return ConformIssue(
            "unknown_effect",
            "effect is not supported by any render profile",
            clip_id=clip.id,
            layer_id=layer.id,
            details={"effect_id": effect.id, "effect_kind": effect.kind},
        )
    if profile is RenderProfile.PROCEDURAL:
        return None
    supported = (
        rule.flat if profile is RenderProfile.FLAT else rule.layered
    )
    if supported and not effect.dynamic:
        return None
    reason = "dynamic_effect" if effect.dynamic else "unsupported_effect"
    message = (
        f"{profile.value} rendering cannot express {reason.replace('_', ' ')} "
        f"{effect.kind!r}"
    )
    return ConformIssue(
        reason,
        message,
        clip_id=clip.id,
        layer_id=layer.id,
        details={"effect_id": effect.id, "effect_kind": effect.kind},
    )


def _check_render_capabilities(
    timeline: Timeline, profile: RenderProfile
) -> None:
    issues: list[ConformIssue] = []
    for clip in timeline.clips:
        if profile is RenderProfile.FLAT and not clip.safe_area.is_static:
            issues.append(
                ConformIssue(
                    "dynamic_safe_area",
                    "flat rendering cannot preserve a frame-varying safe area",
                    clip_id=clip.id,
                    details={"keyframe_count": len(clip.safe_area.keyframes)},
                )
            )
        for layer in clip.layers:
            if profile is RenderProfile.FLAT:
                if not layer.transform.is_static:
                    issues.append(
                        ConformIssue(
                            "dynamic_layer_transform",
                            "flat rendering cannot preserve a frame-varying transform",
                            clip_id=clip.id,
                            layer_id=layer.id,
                        )
                    )
                if layer.text_bounds is not None and not layer.text_bounds.is_static:
                    issues.append(
                        ConformIssue(
                            "dynamic_text_bounds",
                            "flat rendering cannot preserve frame-varying text bounds",
                            clip_id=clip.id,
                            layer_id=layer.id,
                        )
                    )
            for effect in layer.effects:
                issue = _effect_issue(effect, clip, layer, profile)
                if issue is not None:
                    issues.append(issue)

    if not issues:
        return
    unknown = [issue for issue in issues if issue.code == "unknown_effect"]
    if unknown:
        raise UnsupportedEffectError(
            "timeline contains effects with no known representation",
            unknown,
        )
    if profile is RenderProfile.FLAT:
        raise FlatRenderRefused(
            "refusing flat render: animation or effect semantics would be lost",
            issues,
        )
    raise UnsupportedEffectError(
        "timeline contains effects unsupported by the layered renderer",
        issues,
    )


def _clip_motion(clip: Clip) -> dict[str, bool]:
    safe_area = not clip.safe_area.is_static
    text_bounds = any(
        layer.text_bounds is not None and not layer.text_bounds.is_static
        for layer in clip.layers
    )
    transform = any(not layer.transform.is_static for layer in clip.layers)
    return {
        "safe_area": safe_area,
        "text_bounds": text_bounds,
        "transform": transform,
        "drift": safe_area or text_bounds or transform,
    }


def _overflow_dict(overflow: Overflow) -> dict[str, Any]:
    result: dict[str, Any] = overflow.as_dict(PRECISION)
    result["outside"] = overflow.outside
    return result


def _frame_count(timeline: Timeline, output_fps: float) -> int:
    if not timeline.clips:
        return 0
    duration = max(clip.end_frame for clip in timeline.clips) / timeline.fps
    return max(0, math.ceil(duration * output_fps - EPSILON))


def _active(position: float, start: float, end: float) -> bool:
    return position + EPSILON >= start and position < end


def conform_timeline(
    source: Timeline | dict[str, Any],
    *,
    profile: RenderProfile | str = RenderProfile.LAYERED,
    width: int | None = None,
    height: int | None = None,
    fps: float | None = None,
    include_frames: bool = True,
) -> ConformResult:
    """Conform a timeline while preserving animated layout metadata.

    The source may be a :class:`Timeline` or its JSON-compatible dictionary.
    Output width, height, and fps default to the source values.
    """

    timeline = source if isinstance(source, Timeline) else parse_timeline(source)
    selected_profile = _profile(profile)
    output_width = (
        timeline.width if width is None else _output_dimension(width, "width")
    )
    output_height = (
        timeline.height if height is None else _output_dimension(height, "height")
    )
    output_fps = timeline.fps if fps is None else _output_rate(fps)

    _check_render_capabilities(timeline, selected_profile)
    scale_x = output_width / timeline.width
    scale_y = output_height / timeline.height
    output_scale = Affine.scale(scale_x, scale_y)
    output_frame = Rect(0.0, 0.0, float(output_width), float(output_height))

    clip_motion = {clip.id: _clip_motion(clip) for clip in timeline.clips}
    drift_clips = tuple(
        clip.id for clip in timeline.clips if clip_motion[clip.id]["drift"]
    )
    all_violations: list[Violation] = []
    frame_plans: list[dict[str, Any]] = []
    frame_total = _frame_count(timeline, output_fps)

    for frame_index in range(frame_total):
        time_seconds = frame_index / output_fps
        source_position = time_seconds * timeline.fps
        clip_plans: list[dict[str, Any]] = []
        for clip in timeline.clips:
            if not _active(source_position, clip.start_frame, clip.end_frame):
                continue
            safe_area = clip.safe_area.sample(source_position).scaled(
                scale_x, scale_y
            )
            motion = clip_motion[clip.id]
            layer_plans: list[dict[str, Any]] = []
            for layer in clip.layers:
                if not _active(source_position, layer.start_frame, layer.end_frame):
                    continue
                matrix = output_scale.compose(
                    layer.transform.sample(source_position).matrix
                )
                local_rects = (
                    layer.text_bounds.sample(source_position)
                    if layer.text_bounds is not None
                    else ()
                )
                quads: list[list[list[float]]] = []
                safe_overflow: list[dict[str, Any]] = []
                frame_overflow: list[dict[str, Any]] = []
                for region_index, local_rect in enumerate(local_rects):
                    points = tuple(transform_rect(local_rect, matrix))
                    quads.append([_point(point) for point in points])
                    inside_safe = overflow_against_rect(list(points), safe_area)
                    inside_frame = overflow_against_rect(list(points), output_frame)
                    safe_overflow.append(_overflow_dict(inside_safe))
                    frame_overflow.append(_overflow_dict(inside_frame))
                    if inside_safe.outside:
                        all_violations.append(
                            Violation(
                                "safe_area_overflow",
                                frame_index,
                                clip.id,
                                layer.id,
                                region_index,
                                motion["drift"],
                                inside_safe,
                                safe_area,
                                points,
                            )
                        )
                    if inside_frame.outside:
                        all_violations.append(
                            Violation(
                                "frame_overflow",
                                frame_index,
                                clip.id,
                                layer.id,
                                region_index,
                                motion["drift"],
                                inside_frame,
                                output_frame,
                                points,
                            )
                        )
                layer_plans.append(
                    {
                        "id": layer.id,
                        "kind": layer.kind,
                        "transform": _matrix(matrix),
                        "text_bounds_local": [
                            _rect(bounds) for bounds in local_rects
                        ],
                        "text_quads": quads,
                        "containment": {
                            "safe_area": safe_overflow,
                            "frame": frame_overflow,
                        },
                        "effects": [
                            {
                                "id": effect.id,
                                "kind": effect.kind,
                                "dynamic": effect.dynamic,
                            }
                            for effect in layer.effects
                        ],
                    }
                )
            clip_plans.append(
                {
                    "id": clip.id,
                    "safe_area": _rect(safe_area),
                    "drift": motion["drift"],
                    "layers": layer_plans,
                }
            )
        if include_frames:
            frame_plans.append(
                {
                    "frame": frame_index,
                    "time_seconds": _rounded(time_seconds),
                    "clips": clip_plans,
                }
            )

    document = _build_document(
        timeline,
        selected_profile,
        output_width,
        output_height,
        output_fps,
        scale_x,
        scale_y,
        output_scale,
        clip_motion,
        all_violations,
        frame_plans if include_frames else None,
    )
    return ConformResult(
        document,
        tuple(sorted(all_violations, key=lambda item: item.sort_key)),
        drift_clips,
    )


def _output_time(source_frame: float, input_fps: float, output_fps: float) -> float:
    return source_frame / input_fps * output_fps


def _migrate_safe_area(
    clip: Clip,
    input_fps: float,
    output_fps: float,
    scale_x: float,
    scale_y: float,
) -> list[dict[str, Any]]:
    return [
        {
            "source_frame": _rounded(key.frame),
            "frame": _rounded(_output_time(key.frame, input_fps, output_fps)),
            "rect": _rect(key.value.scaled(scale_x, scale_y)),
        }
        for key in clip.safe_area.keyframes
    ]


def _migrate_layer(
    layer: Layer,
    input_fps: float,
    output_fps: float,
    output_scale: Affine,
) -> dict[str, Any]:
    document: dict[str, Any] = {
        "id": layer.id,
        "kind": layer.kind,
        "start_frame": _rounded(_output_time(layer.start_frame, input_fps, output_fps)),
        "end_frame": _rounded(_output_time(layer.end_frame, input_fps, output_fps)),
        "text": layer.text,
        "effects": [
            {
                "id": effect.id,
                "kind": effect.kind,
                "dynamic": effect.dynamic,
                "params": effect.params,
            }
            for effect in layer.effects
        ],
        "transform_keyframes": [
            {
                "source_frame": _rounded(key.frame),
                "frame": _rounded(_output_time(key.frame, input_fps, output_fps)),
                "matrix": _matrix(output_scale.compose(key.value.matrix)),
            }
            for key in layer.transform.keyframes
        ],
    }
    if layer.text_bounds is not None:
        document["text_bounds_keyframes"] = [
            {
                "source_frame": _rounded(key.frame),
                "frame": _rounded(_output_time(key.frame, input_fps, output_fps)),
                "rects": [_rect(bounds) for bounds in key.value],
            }
            for key in layer.text_bounds.keyframes
        ]
    return document


def _group_violations(violations: Iterable[Violation]) -> list[dict[str, Any]]:
    ordered = sorted(
        violations,
        key=lambda item: (
            item.clip_id,
            item.layer_id,
            item.code,
            item.region,
            item.frame,
        ),
    )
    groups: list[dict[str, Any]] = []
    current: dict[str, Any] | None = None
    current_key: tuple[str, str, str, int] | None = None
    for violation in ordered:
        key = (
            violation.clip_id,
            violation.layer_id,
            violation.code,
            violation.region,
        )
        contiguous = (
            current is not None
            and current_key == key
            and violation.frame == current["frame_end"] + 1
        )
        if not contiguous:
            current = {
                "code": violation.code,
                "clip_id": violation.clip_id,
                "layer_id": violation.layer_id,
                "region": violation.region,
                "frame_start": violation.frame,
                "frame_end": violation.frame,
                "worst_frame": violation.frame,
                "occurrences": 1,
                "max_overflow_px": _rounded(violation.overflow.maximum),
                "sides": violation.overflow.as_dict(PRECISION),
                "safe_area": _rect(violation.safe_area),
                "text_quad": [_point(point) for point in violation.text_quad],
                "drift": violation.drift,
            }
            groups.append(current)
            current_key = key
            continue
        current["frame_end"] = violation.frame
        current["occurrences"] += 1
        current["drift"] = current["drift"] or violation.drift
        if violation.overflow.maximum > current["max_overflow_px"] + EPSILON:
            current["worst_frame"] = violation.frame
            current["max_overflow_px"] = _rounded(violation.overflow.maximum)
            current["sides"] = violation.overflow.as_dict(PRECISION)
            current["safe_area"] = _rect(violation.safe_area)
            current["text_quad"] = [_point(point) for point in violation.text_quad]
    return groups


def _build_document(
    timeline: Timeline,
    profile: RenderProfile,
    output_width: int,
    output_height: int,
    output_fps: float,
    scale_x: float,
    scale_y: float,
    output_scale: Affine,
    clip_motion: dict[str, dict[str, bool]],
    violations: list[Violation],
    frame_plans: list[dict[str, Any]] | None,
) -> dict[str, Any]:
    grouped = _group_violations(violations)
    safe_frames = {item.frame for item in violations if item.code == "safe_area_overflow"}
    frame_frames = {item.frame for item in violations if item.code == "frame_overflow"}
    affected_layers = sorted({item.layer_id for item in violations})
    drifting_clips = [
        clip.id for clip in timeline.clips if clip_motion[clip.id]["drift"]
    ]

    clips: list[dict[str, Any]] = []
    for clip in timeline.clips:
        clips.append(
            {
                "id": clip.id,
                "start_frame": _rounded(
                    _output_time(clip.start_frame, timeline.fps, output_fps)
                ),
                "end_frame": _rounded(
                    _output_time(clip.end_frame, timeline.fps, output_fps)
                ),
                "motion": dict(clip_motion[clip.id]),
                "safe_area_keyframes": _migrate_safe_area(
                    clip, timeline.fps, output_fps, scale_x, scale_y
                ),
                "layers": [
                    _migrate_layer(layer, timeline.fps, output_fps, output_scale)
                    for layer in clip.layers
                ],
            }
        )

    document: dict[str, Any] = {
        "format": "timeline-conform/1",
        "profile": profile.value,
        "source": {
            "width": timeline.width,
            "height": timeline.height,
            "fps": timeline.fps,
        },
        "output": {
            "width": output_width,
            "height": output_height,
            "fps": output_fps,
            "frame_count": _frame_count(timeline, output_fps),
        },
        "clips": clips,
        "validation": {
            "ok": not violations,
            "checked_frames": _frame_count(timeline, output_fps),
            "drift_clips": drifting_clips,
            "issues": grouped,
            "summary": {
                "issue_count": len(grouped),
                "violation_occurrences": len(violations),
                "safe_area_overflow_frames": len(safe_frames),
                "frame_overflow_frames": len(frame_frames),
                "affected_layers": affected_layers,
                "drifting_clips": drifting_clips,
            },
        },
    }
    if frame_plans is not None:
        document["frames"] = frame_plans
    return document
