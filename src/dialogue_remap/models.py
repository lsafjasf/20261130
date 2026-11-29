"""Shared frame-accurate data models for migration planning."""

from __future__ import annotations

from dataclasses import dataclass, field
from typing import Any

from .timecode import TimecodeRate


@dataclass(frozen=True)
class Interval:
    begin: int
    end: int

    def __post_init__(self) -> None:
        if self.begin < 0 or self.end < self.begin:
            raise ValueError(f"invalid interval: {self.begin}..{self.end}")

    @property
    def duration(self) -> int:
        return self.end - self.begin

    @property
    def empty(self) -> bool:
        return self.duration == 0

    def overlap(self, other: "Interval") -> "Interval | None":
        begin = max(self.begin, other.begin)
        end = min(self.end, other.end)
        return Interval(begin, end) if end > begin else None

    def intersects(self, other: "Interval") -> bool:
        return self.overlap(other) is not None

    def subtract(self, other: "Interval") -> list["Interval"]:
        overlap = self.overlap(other)
        if overlap is None:
            return [self]
        pieces: list[Interval] = []
        if self.begin < overlap.begin:
            pieces.append(Interval(self.begin, overlap.begin))
        if overlap.end < self.end:
            pieces.append(Interval(overlap.end, self.end))
        return pieces


@dataclass(frozen=True)
class EditEvent:
    event_no: int
    reel: str
    track: str
    transition: str
    source_in: int
    source_out: int
    record_in: int
    record_out: int
    transition_frames: int = 0
    clip_name: str = ""
    source_file: str = ""
    line_no: int = 0

    @property
    def source_interval(self) -> Interval:
        return Interval(self.source_in, self.source_out)

    @property
    def record_interval(self) -> Interval:
        return Interval(self.record_in, self.record_out)

    @property
    def source_duration(self) -> int:
        return self.source_out - self.source_in

    @property
    def record_duration(self) -> int:
        return self.record_out - self.record_in

    @property
    def is_speed_edit(self) -> bool:
        return self.source_duration != self.record_duration

    def validate(self) -> list[str]:
        errors: list[str] = []
        if self.source_out <= self.source_in:
            errors.append("source OUT must be after source IN")
        if self.record_out <= self.record_in:
            errors.append("record OUT must be after record IN")
        if not self.reel and not self.name:
            errors.append("reel or clip name is required")
        if not self.track:
            errors.append("track is empty")
        if self.transition_frames < 0:
            errors.append("transition duration cannot be negative")
        return errors


@dataclass
class AudioSegment:
    id: str
    reel: str
    source_in: int | None = None
    source_out: int | None = None
    record_in: int | None = None
    record_out: int | None = None
    name: str = ""
    track: str = ""
    fade_in_frames: int = 0
    fade_out_frames: int = 0
    crossfade_in: bool = False
    crossfade_out: bool = False
    notes: str = ""

    @property
    def source_interval(self) -> Interval | None:
        if self.source_in is None or self.source_out is None:
            return None
        return Interval(self.source_in, self.source_out)

    @property
    def record_interval(self) -> Interval | None:
        if self.record_in is None or self.record_out is None:
            return None
        return Interval(self.record_in, self.record_out)

    @property
    def has_fade(self) -> bool:
        return (
            self.fade_in_frames > 0
            or self.fade_out_frames > 0
            or self.crossfade_in
            or self.crossfade_out
        )

    def validate(self) -> list[str]:
        errors: list[str] = []
        if not self.id:
            errors.append("id is empty")
        if not self.reel:
            errors.append("reel is empty")
        if self.source_interval is not None and self.source_interval.empty:
            errors.append("source OUT must be after source IN")
        if self.record_interval is not None and self.record_interval.empty:
            errors.append("record OUT must be after record IN")
        if self.fade_in_frames < 0 or self.fade_out_frames < 0:
            errors.append("fade duration cannot be negative")
        if self.source_interval is not None:
            if self.fade_in_frames > self.source_interval.duration:
                errors.append("fade IN is longer than the source event")
            if self.fade_out_frames > self.source_interval.duration:
                errors.append("fade OUT is longer than the source event")
        return errors


@dataclass
class MigrationIssue:
    code: str
    severity: str
    message: str
    segment_id: str = ""
    action: str = "review"
    source: Interval | None = None
    old_record: Interval | None = None
    new_record: Interval | None = None
    edl_events: list[int] = field(default_factory=list)
    details: dict[str, Any] = field(default_factory=dict)

    def to_dict(self, rate: TimecodeRate) -> dict[str, Any]:
        result: dict[str, Any] = {
            "code": self.code,
            "severity": self.severity,
            "action": self.action,
            "message": self.message,
        }
        if self.segment_id:
            result["segment_id"] = self.segment_id
        for key, interval in (
            ("source", self.source),
            ("old_record", self.old_record),
            ("new_record", self.new_record),
        ):
            if interval is not None:
                result[f"{key}_in"] = rate.format(interval.begin)
                result[f"{key}_out"] = rate.format(interval.end)
        if self.edl_events:
            result["edl_events"] = self.edl_events
        if self.details:
            result["details"] = self.details
        return result


@dataclass
class MigratedSegment:
    id: str
    origin_id: str
    reel: str
    source: Interval
    record: Interval
    edl_events: list[int]
    name: str = ""
    track: str = ""
    old_record: Interval | None = None
    status: str = "migrated"
    time_stretch: float = 1.0
    issue_codes: list[str] = field(default_factory=list)
    notes: str = ""

    def validate(self) -> list[str]:
        errors: list[str] = []
        if self.time_stretch != 1.0:
            errors.append("time stretching is not permitted")
        if self.source.duration != self.record.duration:
            errors.append("source and record durations must stay equal")
        if not self.edl_events:
            errors.append("migrated segment must reference an EDL event")
        return errors

    def to_dict(self, rate: TimecodeRate) -> dict[str, Any]:
        result: dict[str, Any] = {
            "id": self.id,
            "origin_id": self.origin_id,
            "name": self.name,
            "reel": self.reel,
            "track": self.track,
            "status": self.status,
            "source_in": rate.format(self.source.begin),
            "source_out": rate.format(self.source.end),
            "record_in": rate.format(self.record.begin),
            "record_out": rate.format(self.record.end),
            "duration_frames": self.record.duration,
            "edl_events": self.edl_events,
            "time_stretch": self.time_stretch,
            "issue_codes": self.issue_codes,
            "notes": self.notes,
        }
        if self.old_record is not None:
            result["old_record_in"] = rate.format(self.old_record.begin)
            result["old_record_out"] = rate.format(self.old_record.end)
            result["record_shift_frames"] = self.record.begin - self.old_record.begin
        return result


@dataclass
class DroppedSegment:
    id: str
    reason: str
    message: str
    source: Interval | None = None
    old_record: Interval | None = None
    name: str = ""

    def to_dict(self, rate: TimecodeRate) -> dict[str, Any]:
        result: dict[str, Any] = {
            "id": self.id,
            "name": self.name,
            "reason": self.reason,
            "message": self.message,
        }
        if self.source is not None:
            result["source_in"] = rate.format(self.source.begin)
            result["source_out"] = rate.format(self.source.end)
        if self.old_record is not None:
            result["old_record_in"] = rate.format(self.old_record.begin)
            result["old_record_out"] = rate.format(self.old_record.end)
        return result


@dataclass
class CrossfadeCandidate:
    left_segment_id: str
    right_segment_id: str
    record_in: int
    record_out: int
    duration_frames: int
    source: str
    requires_remix: bool = True

    def to_dict(self, rate: TimecodeRate) -> dict[str, Any]:
        return {
            "left_segment_id": self.left_segment_id,
            "right_segment_id": self.right_segment_id,
            "record_in": rate.format(self.record_in),
            "record_out": rate.format(self.record_out),
            "duration_frames": self.duration_frames,
            "source": self.source,
            "requires_remix": self.requires_remix,
        }


@dataclass
class MigrationPlan:
    rate: TimecodeRate
    picture_start: int
    picture_end: int
    segments: list[MigratedSegment] = field(default_factory=list)
    dropped: list[DroppedSegment] = field(default_factory=list)
    issues: list[MigrationIssue] = field(default_factory=list)
    crossfades: list[CrossfadeCandidate] = field(default_factory=list)
    source_edl: str = ""
    audio_source: str = ""

    def counts(self) -> dict[str, int]:
        issues_by_action: dict[str, int] = {}
        for issue in self.issues:
            issues_by_action[issue.action] = issues_by_action.get(issue.action, 0) + 1
        return {
            "migrated_segments": len(self.segments),
            "dropped_events": len(self.dropped),
            "issues": len(self.issues),
            "rerecord": issues_by_action.get("rerecord", 0),
            "remix": issues_by_action.get("remix", 0),
            "review": issues_by_action.get("review", 0),
            "crossfade_candidates": len(self.crossfades),
        }

    def to_dict(self) -> dict[str, Any]:
        return {
            "schema": "dialogue-remap-plan/v1",
            "rate": {"fps": self.rate.fps, "drop_frame": self.rate.drop_frame},
            "picture": {
                "record_in": self.rate.format(self.picture_start),
                "record_out": self.rate.format(self.picture_end),
                "duration_frames": self.picture_end - self.picture_start,
            },
            "policy": {
                "time_stretch": "forbidden",
                "event_mapping": "discrete source-time overlap; one-to-one frame offsets",
                "crossfades": "old timeline crossfades are never copied verbatim",
            },
            "summary": self.counts(),
            "segments": [segment.to_dict(self.rate) for segment in self.segments],
            "dropped": [event.to_dict(self.rate) for event in self.dropped],
            "issues": [issue.to_dict(self.rate) for issue in self.issues],
            "crossfade_candidates": [
                crossfade.to_dict(self.rate) for crossfade in self.crossfades
            ],
            "inputs": {"edl": self.source_edl, "audio_segments": self.audio_source},
        }
