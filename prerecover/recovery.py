from __future__ import annotations

import bisect
import statistics
from dataclasses import dataclass
from typing import Callable

from .models import MediaInfo, PacketInfo, RecoveryError, RecoverySelection


TIMELINE_TOLERANCE = 0.002


@dataclass(frozen=True)
class StartCandidate:
    keyframe_anchor: float
    start: float


@dataclass(frozen=True)
class CandidateCheck:
    candidate: StartCandidate
    ok: bool
    message: str = ""


def _relative(value: float, origin: float) -> float:
    return value - origin


def trigger_offset(media: MediaInfo, trigger: str | float | None) -> float:
    if trigger in (None, "end"):
        result = media.duration
    else:
        try:
            result = float(trigger)
        except (TypeError, ValueError) as exc:
            raise RecoveryError(
                "trigger must be 'end' or seconds relative to the source start"
            ) from exc
    if result <= 0:
        raise RecoveryError("trigger offset must be greater than zero")
    if result > media.duration + 0.1:
        raise RecoveryError(
            f"trigger offset {result:.3f}s is beyond source duration "
            f"{media.duration:.3f}s"
        )
    return min(result, media.duration)


def requested_start(trigger: float, pre_roll: float | None) -> float:
    if pre_roll is None:
        return 0.0
    if pre_roll < 0:
        raise RecoveryError("pre-roll cannot be negative")
    return max(0.0, trigger - pre_roll)


def first_audio_sample(media: MediaInfo) -> float | None:
    if media.audio is None or media.audio.first_sample is None:
        return None
    return max(0.0, _relative(media.audio.first_sample.pts, media.start_time))


def iter_candidates(
    media: MediaInfo,
    desired_start: float,
    trigger: float,
) -> list[StartCandidate]:
    if media.video is None:
        raise RecoveryError("source has no video stream")
    anchors = sorted(
        {
            max(0.0, _relative(packet.pts, media.start_time))
            for packet in media.video.keyframes
            if packet.pts is not None
        }
    )
    if not anchors:
        raise RecoveryError("source contains no video keyframe")

    first = bisect.bisect_right(anchors, desired_start + TIMELINE_TOLERANCE) - 1
    index = max(0, first)
    candidates: list[StartCandidate] = []
    for anchor in anchors[index:]:
        start = max(desired_start, anchor)
        if start >= trigger - TIMELINE_TOLERANCE:
            break
        candidates.append(StartCandidate(keyframe_anchor=anchor, start=start))
    if not candidates:
        raise RecoveryError(
            "no keyframe can provide a complete range before the trigger",
            details={
                "desired_start_seconds": desired_start,
                "trigger_offset_seconds": trigger,
                "keyframes_seconds": anchors,
            },
        )
    return candidates


def choose_candidate(
    candidates: list[StartCandidate],
    check: Callable[[StartCandidate], CandidateCheck],
) -> tuple[StartCandidate, list[CandidateCheck]]:
    checks: list[CandidateCheck] = []
    for candidate in candidates:
        result = check(candidate)
        checks.append(result)
        if result.ok:
            return candidate, checks
    raise RecoveryError(
        "all keyframe candidates failed strict decoding",
        details={
            "attempts": [
                {
                    "keyframe_anchor_seconds": item.candidate.keyframe_anchor,
                    "start_seconds": item.candidate.start,
                    "error": item.message,
                }
                for item in checks
            ]
        },
    )


def _median_interval(packets: list[PacketInfo]) -> float | None:
    durations = [
        packet.duration
        for packet in packets
        if packet.duration is not None and packet.duration > 0
    ]
    if durations:
        return statistics.median(durations)
    return None


def detect_pts_gaps(
    packets: list[PacketInfo],
    origin: float,
    start: float,
    end: float,
) -> list[dict[str, float]]:
    points = sorted(
        {
            round(_relative(packet.pts, origin), 6)
            for packet in packets
            if packet.pts is not None
            and start - TIMELINE_TOLERANCE
            <= _relative(packet.pts, origin)
            <= end + TIMELINE_TOLERANCE
        }
    )
    if len(points) < 2:
        return []
    interval = _median_interval(packets)
    threshold = max(0.2, (interval or 0.0) * 3.0)
    gaps: list[dict[str, float]] = []
    for previous, current in zip(points, points[1:]):
        delta = current - previous
        if delta > threshold:
            gaps.append(
                {
                    "after_seconds": previous,
                    "before_seconds": current,
                    "gap_seconds": delta,
                }
            )
    return gaps


def selection_from_candidate(
    media: MediaInfo,
    candidate: StartCandidate,
    trigger: float,
    nominal_start: float,
    skipped: list[float],
) -> RecoverySelection:
    first_keyframe = None
    if media.video and media.video.keyframes:
        first_keyframe = _relative(media.video.keyframes[0].pts or 0.0, media.start_time)
    audio_start = first_audio_sample(media)
    return RecoverySelection(
        recover_start=candidate.start,
        keyframe_anchor=candidate.keyframe_anchor,
        first_keyframe=first_keyframe,
        first_audio_sample=audio_start,
        requested_start=nominal_start,
        trigger_offset=trigger,
        skipped_keyframes=tuple(skipped),
    )
