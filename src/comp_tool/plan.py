"""Comp plan data model, validation and adjustable boundaries.

A plan is an edit decision list. Each segment is one word (or one breath)
assigned to exactly one source take, with separately adjustable source and
timeline boundaries. Boundary moves are recorded in an audit trail.
"""

from __future__ import annotations

import json
from dataclasses import dataclass, field, asdict
from pathlib import Path
from typing import Any

from .audioio import sec_to_samples


class PlanError(ValueError):
    """Raised when a comp plan is structurally or policy invalid."""


@dataclass
class TakeSpec:
    name: str
    path: str
    latency_seconds: float = 0.0


@dataclass
class Segment:
    id: str
    kind: str  # "word" or "breath"
    label: str
    take: str | None
    source_start: float
    source_end: float
    timeline_start: float
    timeline_end: float
    fade_in_ms: float = 8.0
    fade_out_ms: float = 8.0
    fade_curve: str = "equal_power"
    note: str = ""
    boundary_history: list[dict[str, Any]] = field(default_factory=list)

    def duration(self) -> float:
        return self.source_end - self.source_start

    def to_dict(self) -> dict[str, Any]:
        return asdict(self)


@dataclass
class CompPlan:
    line_id: str
    sample_rate: int
    takes: list[TakeSpec]
    segments: list[Segment]
    policy: dict[str, Any] = field(default_factory=dict)

    def take_names(self) -> list[str]:
        return [take.name for take in self.takes]

    def take_by_name(self, name: str) -> TakeSpec:
        for take in self.takes:
            if take.name == name:
                return take
        raise PlanError(f"unknown take: {name}")

    def assigned_segments(self) -> list[Segment]:
        return [segment for segment in self.segments if segment.take]

    def to_dict(self) -> dict[str, Any]:
        return {
            "line_id": self.line_id,
            "sample_rate": self.sample_rate,
            "policy": self.policy,
            "takes": [asdict(take) for take in self.takes],
            "segments": [segment.to_dict() for segment in self.segments],
        }

    def save(self, path: str | Path) -> None:
        Path(path).parent.mkdir(parents=True, exist_ok=True)
        Path(path).write_text(
            json.dumps(self.to_dict(), ensure_ascii=False, indent=2), encoding="utf-8"
        )


def load_plan(path: str | Path) -> CompPlan:
    raw = json.loads(Path(path).read_text(encoding="utf-8"))
    takes = [TakeSpec(**take) for take in raw["takes"]]
    segments = [Segment(**segment) for segment in raw["segments"]]
    return CompPlan(
        line_id=raw["line_id"],
        sample_rate=raw["sample_rate"],
        takes=takes,
        segments=segments,
        policy=raw.get("policy", {}),
    )


def validate_plan(plan: CompPlan) -> list[str]:
    """Return a list of human-readable problems; empty list means valid."""
    problems: list[str] = []
    names = plan.take_names()
    if len(names) != len(set(names)):
        problems.append("take names must be unique")

    if not plan.segments:
        problems.append("plan contains no segments")
        return problems

    unassigned = [segment.id for segment in plan.segments if not segment.take]
    if unassigned:
        problems.append(f"unassigned segments: {', '.join(unassigned)}")

    previous_end = None
    for index, segment in enumerate(plan.segments):
        if segment.kind not in ("word", "breath"):
            problems.append(f"{segment.id}: kind must be 'word' or 'breath'")
        if segment.take and segment.take not in names:
            problems.append(f"{segment.id}: take '{segment.take}' is not declared")
        if segment.source_end <= segment.source_start:
            problems.append(f"{segment.id}: source range is empty or reversed")
        if segment.timeline_end <= segment.timeline_start:
            problems.append(f"{segment.id}: timeline range is empty or reversed")
        source_dur = segment.source_end - segment.source_start
        timeline_dur = segment.timeline_end - segment.timeline_start
        if abs(source_dur - timeline_dur) > 1.0 / plan.sample_rate:
            problems.append(
                f"{segment.id}: source duration {source_dur:.4f}s != timeline "
                f"duration {timeline_dur:.4f}s (time-stretching is not allowed)"
            )
        if previous_end is not None:
            gap_seconds = segment.timeline_start - previous_end
            if abs(gap_seconds) > 1.0 / plan.sample_rate:
                problems.append(
                    f"{segment.id}: timeline must tile contiguously "
                    f"(gap/overlap {gap_seconds * 1000.0:.2f}ms); crossfades are "
                    "applied by the renderer at shared edges"
                )
        previous_end = segment.timeline_end
        for boundary in ("fade_in_ms", "fade_out_ms"):
            if getattr(segment, boundary) < 0:
                problems.append(f"{segment.id}: {boundary} must be >= 0")

    assigned = plan.assigned_segments()
    word_segments = [segment for segment in assigned if segment.kind == "word"]
    if word_segments:
        chosen = {segment.take for segment in word_segments}
        if len(word_segments) > 1 and len(chosen) == 1:
            override = plan.policy.get("allow_single_take_line", False)
            if not override:
                problems.append(
                    "all word segments come from one take; automatic whole-line "
                    "selection is forbidden. Assign words from multiple punch-in "
                    "takes, or set policy.allow_single_take_line=true with a reason."
                )
    return problems


def adjust_boundary(
    plan: CompPlan,
    segment_id: str,
    edge: str,
    new_time_seconds: float,
    reason: str,
    sample_rate: int | None = None,
) -> Segment:
    """Move an edit point while keeping the timeline tiled.

    Moving the start of segment *i* also moves the end of segment *i-1*, and
    vice versa. Each segment keeps its own source/timeline pairing, so source
    and timeline move together per segment (no time-stretching). Every move is
    appended to ``boundary_history`` for provenance.
    """
    if edge not in ("start", "end"):
        raise PlanError("edge must be 'start' or 'end'")
    index = next(
        (position for position, item in enumerate(plan.segments) if item.id == segment_id),
        None,
    )
    if index is None:
        raise PlanError(f"unknown segment: {segment_id}")
    segment = plan.segments[index]
    if segment is None:
        raise PlanError(f"unknown segment: {segment_id}")

    targets: list[tuple[Segment, str]] = []
    if edge == "start":
        if index == 0:
            raise PlanError("cannot move the start edge of the first segment")
        targets = [(plan.segments[index - 1], "end"), (segment, "start")]
    else:
        if index == len(plan.segments) - 1:
            raise PlanError("cannot move the end edge of the last segment")
        targets = [(segment, "end"), (plan.segments[index + 1], "start")]

    for target, target_edge in targets:
        before = {
            "source_start": target.source_start,
            "source_end": target.source_end,
            "timeline_start": target.timeline_start,
            "timeline_end": target.timeline_end,
        }
        if target_edge == "start":
            delta = new_time_seconds - target.timeline_start
            target.timeline_start = new_time_seconds
            target.source_start += delta
        else:
            delta = new_time_seconds - target.timeline_end
            target.timeline_end = new_time_seconds
            target.source_end += delta
        if target.source_end <= target.source_start:
            raise PlanError(f"{target.id}: adjustment would invert the source range")
        if sample_rate is not None:
            for key in ("source_start", "source_end"):
                value = getattr(target, key)
                setattr(target, key, sec_to_samples(value, sample_rate) / sample_rate)
        target.boundary_history.append(
            {
                "edge": target_edge,
                "reason": reason,
                "before": before,
                "delta_seconds": delta,
                "paired_segment": segment_id,
            }
        )
    return segment
