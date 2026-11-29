"""Timeline input schema and JSON parsing."""

from __future__ import annotations

import math
from dataclasses import dataclass, field
from typing import Any

from .errors import ConformIssue, InputValidationError
from .geometry import Affine, Rect
from .interpolation import (
    Keyframe,
    Track,
    lerp_rect,
    lerp_rect_tuple,
    lerp_transform,
)


@dataclass(frozen=True)
class TransformKey:
    """A decomposed affine transform around an anchor in layer space."""

    tx: float = 0.0
    ty: float = 0.0
    anchor_x: float = 0.0
    anchor_y: float = 0.0
    scale_x: float = 1.0
    scale_y: float = 1.0
    rotate_deg: float = 0.0
    skew_deg: float = 0.0

    def __post_init__(self) -> None:
        values = [getattr(self, name) for name in self.__dataclass_fields__]
        if not all(math.isfinite(value) for value in values):
            raise ValueError("transform values must be finite")
        if self.scale_x == 0 or self.scale_y == 0:
            raise ValueError("transform scale must not be zero")

    @property
    def matrix(self) -> Affine:
        rotation = math.radians(self.rotate_deg)
        skew = math.radians(self.skew_deg)
        cos_r, sin_r = math.cos(rotation), math.sin(rotation)
        tan_s = math.tan(skew)
        rotate_scale_skew = Affine(
            a=cos_r * self.scale_x,
            b=sin_r * self.scale_x,
            c=(cos_r * tan_s - sin_r) * self.scale_y,
            d=(sin_r * tan_s + cos_r) * self.scale_y,
            e=0.0,
            f=0.0,
        )
        return (
            Affine.translate(self.tx, self.ty)
            .compose(Affine.translate(self.anchor_x, self.anchor_y))
            .compose(rotate_scale_skew)
            .compose(Affine.translate(-self.anchor_x, -self.anchor_y))
        )


@dataclass(frozen=True)
class Effect:
    id: str
    kind: str
    dynamic: bool
    params: dict[str, Any] = field(default_factory=dict)


@dataclass(frozen=True)
class Layer:
    id: str
    kind: str
    start_frame: float
    end_frame: float
    text: str | None
    text_bounds: Track[tuple[Rect, ...]] | None
    transform: Track[TransformKey]
    effects: tuple[Effect, ...]


@dataclass(frozen=True)
class Clip:
    id: str
    start_frame: float
    end_frame: float
    safe_area: Track[Rect]
    layers: tuple[Layer, ...]


@dataclass(frozen=True)
class Timeline:
    version: int
    fps: float
    width: int
    height: int
    clips: tuple[Clip, ...]


def _fail(message: str, path: str, **details: Any) -> None:
    raise InputValidationError(
        message,
        [ConformIssue("invalid_value", message, path=path, details=details)],
    )


def _number(value: Any, path: str) -> float:
    if isinstance(value, bool) or not isinstance(value, (int, float)):
        _fail("expected a number", path)
    number = float(value)
    if not math.isfinite(number):
        _fail("expected a finite number", path)
    return number


def _integer(value: Any, path: str) -> int:
    number = _number(value, path)
    if not number.is_integer():
        _fail("expected an integer", path)
    return int(number)


def _positive_int(value: Any, path: str) -> int:
    number = _integer(value, path)
    if number <= 0:
        _fail("expected a positive integer", path)
    return number


def _object(value: Any, path: str) -> dict[str, Any]:
    if not isinstance(value, dict):
        _fail("expected an object", path)
    return value


def _list(value: Any, path: str, *, nonempty: bool = True) -> list[Any]:
    if not isinstance(value, list):
        _fail("expected an array", path)
    if nonempty and not value:
        _fail("array must not be empty", path)
    return value


def _pair(value: Any, path: str) -> tuple[float, float]:
    items = _list(value, path)
    if len(items) != 2:
        _fail("expected a two-element array", path)
    return (_number(items[0], f"{path}[0]"), _number(items[1], f"{path}[1]"))


def _rect(value: Any, path: str) -> Rect:
    items = _list(value, path)
    if len(items) != 4:
        _fail("expected [x, y, width, height]", path)
    try:
        return Rect(*(_number(item, f"{path}[{index}]") for index, item in enumerate(items)))
    except ValueError as error:
        _fail(str(error), path)


def _transform_key(value: Any, path: str) -> TransformKey:
    item = _object(value, path)
    tx, ty = _pair(item.get("translate", [0, 0]), f"{path}.translate")
    anchor_x, anchor_y = _pair(item.get("anchor", [0, 0]), f"{path}.anchor")
    scale_value = item.get("scale", [1, 1])
    if isinstance(scale_value, (int, float)) and not isinstance(scale_value, bool):
        scale_x = scale_y = _number(scale_value, f"{path}.scale")
    else:
        scale_x, scale_y = _pair(scale_value, f"{path}.scale")
    rotate = item.get("rotate_deg", item.get("rotation_deg", item.get("rotate", 0)))
    skew = item.get("skew_deg", item.get("skew", 0))
    try:
        return TransformKey(
            tx=tx,
            ty=ty,
            anchor_x=anchor_x,
            anchor_y=anchor_y,
            scale_x=scale_x,
            scale_y=scale_y,
            rotate_deg=_number(rotate, f"{path}.rotate_deg"),
            skew_deg=_number(skew, f"{path}.skew_deg"),
        )
    except ValueError as error:
        _fail(str(error), path)


def _track(
    value: Any,
    path: str,
    value_parser: Any,
    interpolate: Any,
) -> Track[Any]:
    item = _object(value, path)
    raw_keys = _list(item.get("keyframes"), f"{path}.keyframes")
    keys: list[Keyframe[Any]] = []
    for index, raw_key in enumerate(raw_keys):
        key_path = f"{path}.keyframes[{index}]"
        key = _object(raw_key, key_path)
        frame = _number(key.get("frame"), f"{key_path}.frame")
        keys.append(Keyframe(frame, value_parser(key, key_path)))
    try:
        return Track(tuple(keys), interpolate)
    except ValueError as error:
        _fail(str(error), path)


def _rect_from_key(key: dict[str, Any], path: str) -> Rect:
    return _rect(key.get("rect"), f"{path}.rect")


def _rects_from_key(key: dict[str, Any], path: str) -> tuple[Rect, ...]:
    if "rect" in key:
        return (_rect(key["rect"], f"{path}.rect"),)
    raw_rects = _list(key.get("rects"), f"{path}.rects")
    return tuple(
        _rect(raw_rect, f"{path}.rects[{index}]")
        for index, raw_rect in enumerate(raw_rects)
    )


def _transform_from_key(key: dict[str, Any], path: str) -> TransformKey:
    return _transform_key(key, path)


INTRINSICALLY_DYNAMIC_EFFECTS = {
    "mesh_warp",
    "text_on_path",
    "per_glyph_transform",
    "animated_mask",
    "particle_trail",
}


def _effect(value: Any, path: str, layer_id: str) -> Effect:
    item = _object(value, path)
    kind = item.get("kind")
    if not isinstance(kind, str) or not kind.strip():
        _fail("effect kind must be a non-empty string", f"{path}.kind")
    dynamic = item.get("dynamic", kind in INTRINSICALLY_DYNAMIC_EFFECTS)
    if not isinstance(dynamic, bool):
        _fail("effect dynamic flag must be a boolean", f"{path}.dynamic")
    params = item.get("params", {})
    if not isinstance(params, dict):
        _fail("effect params must be an object", f"{path}.params")
    effect_id = item.get("id", f"{layer_id}:{kind}")
    if not isinstance(effect_id, str) or not effect_id:
        _fail("effect id must be a non-empty string", f"{path}.id")
    return Effect(effect_id, kind, dynamic, dict(params))


def _layer(value: Any, path: str, clip_id: str, clip_start: float, clip_end: float) -> Layer:
    item = _object(value, path)
    layer_id = item.get("id")
    if not isinstance(layer_id, str) or not layer_id.strip():
        _fail("layer id must be a non-empty string", f"{path}.id")
    kind = item.get("kind")
    if not isinstance(kind, str) or not kind.strip():
        _fail("layer kind must be a non-empty string", f"{path}.kind")
    kind = kind.strip().lower()
    start = _number(item.get("start_frame"), f"{path}.start_frame")
    end = _number(item.get("end_frame"), f"{path}.end_frame")
    if end <= start:
        _fail("layer end_frame must be greater than start_frame", path)
    if start < clip_start or end > clip_end:
        _fail(
            "layer range must be inside its clip",
            path,
            clip_id=clip_id,
            clip=(clip_start, clip_end),
            layer=(start, end),
        )

    text = item.get("text")
    if text is not None and not isinstance(text, str):
        _fail("layer text must be a string", f"{path}.text")

    text_bounds: Track[tuple[Rect, ...]] | None = None
    if item.get("text_bounds") is not None:
        text_bounds = _track(
            item["text_bounds"],
            f"{path}.text_bounds",
            _rects_from_key,
            lerp_rect_tuple,
        )
        region_counts = {len(key.value) for key in text_bounds.keyframes}
        if len(region_counts) != 1:
            _fail(
                "all text bound keyframes must contain the same number of regions",
                f"{path}.text_bounds",
            )
    elif kind in {"title", "subtitle"}:
        _fail(
            "title and subtitle layers require text_bounds for overflow validation",
            path,
        )

    if item.get("transform") is None:
        transform = Track(
            (Keyframe(start, TransformKey()),),
            lerp_transform,
        )
    else:
        transform = _track(
            item["transform"],
            f"{path}.transform",
            _transform_from_key,
            lerp_transform,
        )

    raw_effects = _list(item.get("effects", []), f"{path}.effects", nonempty=False)
    effects = tuple(
        _effect(raw_effect, f"{path}.effects[{index}]", layer_id)
        for index, raw_effect in enumerate(raw_effects)
    )
    effect_ids = [effect.id for effect in effects]
    if len(effect_ids) != len(set(effect_ids)):
        _fail("effect ids must be unique within a layer", f"{path}.effects")

    return Layer(
        id=layer_id,
        kind=kind,
        start_frame=start,
        end_frame=end,
        text=text,
        text_bounds=text_bounds,
        transform=transform,
        effects=effects,
    )


def _clip(value: Any, path: str) -> Clip:
    item = _object(value, path)
    clip_id = item.get("id")
    if not isinstance(clip_id, str) or not clip_id.strip():
        _fail("clip id must be a non-empty string", f"{path}.id")
    start = _number(item.get("start_frame"), f"{path}.start_frame")
    end = _number(item.get("end_frame"), f"{path}.end_frame")
    if end <= start:
        _fail("clip end_frame must be greater than start_frame", path)
    safe_area = _track(
        item.get("safe_area"),
        f"{path}.safe_area",
        _rect_from_key,
        lerp_rect,
    )
    raw_layers = _list(item.get("layers", []), f"{path}.layers", nonempty=False)
    layers = tuple(
        _layer(raw_layer, f"{path}.layers[{index}]", clip_id, start, end)
        for index, raw_layer in enumerate(raw_layers)
    )
    layer_ids = [layer.id for layer in layers]
    if len(layer_ids) != len(set(layer_ids)):
        _fail("layer ids must be unique within a clip", f"{path}.layers")
    return Clip(clip_id, start, end, safe_area, layers)


def parse_timeline(value: Any) -> Timeline:
    root = _object(value, "$")
    version = _integer(root.get("version", 1), "$.version")
    if version != 1:
        _fail("unsupported timeline version", "$.version", version=version)
    fps = _number(root.get("fps"), "$.fps")
    if fps <= 0:
        _fail("fps must be positive", "$.fps")

    resolution = root.get("resolution")
    if resolution is not None:
        resolution_obj = _object(resolution, "$.resolution")
        width = _positive_int(resolution_obj.get("width"), "$.resolution.width")
        height = _positive_int(resolution_obj.get("height"), "$.resolution.height")
    else:
        width = _positive_int(root.get("width"), "$.width")
        height = _positive_int(root.get("height"), "$.height")

    raw_clips = _list(root.get("clips"), "$.clips", nonempty=False)
    clips = tuple(
        _clip(raw_clip, f"$.clips[{index}]")
        for index, raw_clip in enumerate(raw_clips)
    )
    clip_ids = [clip.id for clip in clips]
    if len(clip_ids) != len(set(clip_ids)):
        _fail("clip ids must be unique", "$.clips")
    return Timeline(version, fps, width, height, clips)
