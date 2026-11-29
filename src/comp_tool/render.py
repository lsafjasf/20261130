"""Sample-accurate comp renderer with crossfades and provenance reports."""

from __future__ import annotations

from pathlib import Path

import numpy as np

from .audioio import load_wav, save_wav, samples_to_sec, to_mono
from .plan import CompPlan, Segment, validate_plan


def _fade_gain(length: int, curve: str, fade_in: bool) -> np.ndarray:
    if length <= 0:
        return np.ones(0)
    position = np.linspace(0.0, 1.0, length, endpoint=False)
    if curve == "linear":
        gain = position
    else:  # equal power
        gain = np.sin(position * np.pi / 2.0) ** 2
    return gain if fade_in else gain[::-1]


def _take_samples(
    cache: dict[str, tuple[np.ndarray, int]], plan: CompPlan, take_name: str
) -> tuple[np.ndarray, int]:
    if take_name not in cache:
        spec = plan.take_by_name(take_name)
        cache[take_name] = load_wav(spec.path)
    return cache[take_name]


def render_comp(plan: CompPlan, output_path: str | Path) -> dict:
    problems = validate_plan(plan)
    if problems:
        raise ValueError("invalid comp plan: " + "; ".join(problems))

    sample_rate = plan.sample_rate
    cache: dict[str, tuple[np.ndarray, int]] = {}
    total_length = max(
        int(round(segment.timeline_end * sample_rate)) for segment in plan.segments
    )
    output = np.zeros(total_length, dtype=np.float64)
    report_segments: list[dict] = []
    count = len(plan.segments)

    boundary_xfade: list[int] = [0] * count
    for index in range(1, count):
        previous = plan.segments[index - 1]
        current = plan.segments[index]
        boundary_xfade[index] = int(
            round(
                min(previous.fade_out_ms, current.fade_in_ms) / 1000.0 * sample_rate
            )
        )

    for index, segment in enumerate(plan.segments):
        data, file_rate = _take_samples(cache, plan, segment.take)
        if file_rate != sample_rate:
            raise ValueError(
                f"{segment.id}: take '{segment.take}' sample rate {file_rate} "
                f"does not match plan rate {sample_rate}"
            )
        mono = to_mono(data)
        spec = plan.take_by_name(segment.take)
        lag = int(round(spec.latency_seconds * sample_rate))

        nominal_src_start = int(round(segment.source_start * sample_rate))
        nominal_src_end = int(round(segment.source_end * sample_rate))
        tl_start = int(round(segment.timeline_start * sample_rate))
        tl_end = int(round(segment.timeline_end * sample_rate))

        xfade_left = boundary_xfade[index] if index > 0 else 0
        xfade_right = boundary_xfade[index + 1] if index + 1 < count else 0
        ext_src_start = nominal_src_start + lag - xfade_left
        ext_src_end = nominal_src_end + lag + xfade_right
        ext_tl_start = tl_start - xfade_left
        ext_tl_end = tl_end + xfade_right
        if ext_src_start < 0:
            shift = -ext_src_start
            ext_src_start += shift
            ext_tl_start += shift
        if ext_src_end > mono.size:
            shift = ext_src_end - mono.size
            ext_src_end -= shift
            ext_tl_end -= shift
        clip = mono[ext_src_start:ext_src_end].astype(np.float64).copy()

        if clip.size != ext_tl_end - ext_tl_start:
            raise ValueError(
                f"{segment.id}: compensated source/timeline sample counts differ"
            )

        gain = np.ones(clip.size)
        if index == 0:
            edge = min(clip.size, int(round(segment.fade_in_ms / 1000.0 * sample_rate)))
            if edge:
                gain[:edge] *= _fade_gain(edge, segment.fade_curve, True)
        elif xfade_left:
            gain[:xfade_left] *= _fade_gain(xfade_left, segment.fade_curve, True)
        if index == count - 1:
            edge = min(clip.size, int(round(segment.fade_out_ms / 1000.0 * sample_rate)))
            if edge:
                gain[clip.size - edge :] *= _fade_gain(edge, segment.fade_curve, False)
        elif xfade_right:
            gain[clip.size - xfade_right :] *= _fade_gain(
                xfade_right, segment.fade_curve, False
            )
        clip *= gain

        output[ext_tl_start:ext_tl_end] += clip

        boundary = None
        if index:
            previous = plan.segments[index - 1]
            boundary = {
                "at_seconds": round(samples_to_sec(tl_start, sample_rate), 6),
                "crossfade_ms": round(xfade_left / sample_rate * 1000.0, 3),
                "from_take": previous.take,
                "to_take": segment.take,
                "same_take": previous.take == segment.take,
            }

        report_segments.append(
            {
                "segment_id": segment.id,
                "kind": segment.kind,
                "label": segment.label,
                "take": segment.take,
                "latency_compensated_seconds": spec.latency_seconds,
                "source_range_seconds": [
                    round(segment.source_start, 6),
                    round(segment.source_end, 6),
                ],
                "timeline_range_seconds": [
                    round(segment.timeline_start, 6),
                    round(segment.timeline_end, 6),
                ],
                "fade_in_ms": segment.fade_in_ms,
                "fade_out_ms": segment.fade_out_ms,
                "fade_curve": segment.fade_curve,
                "boundary_adjustments": len(segment.boundary_history),
                "crossfade_in": boundary,
                "note": segment.note,
            }
        )

    peak = float(np.max(np.abs(output))) if output.size else 0.0
    save_wav(output_path, output, sample_rate)
    return {
        "line_id": plan.line_id,
        "output": str(output_path),
        "sample_rate": sample_rate,
        "frames": int(output.size),
        "duration_seconds": round(samples_to_sec(output.size, sample_rate), 6),
        "peak_amplitude": round(peak, 6),
        "clipped": peak >= 0.999,
        "distinct_word_takes": sorted(
            {segment.take for segment in plan.segments if segment.kind == "word"}
        ),
        "segments": report_segments,
    }
