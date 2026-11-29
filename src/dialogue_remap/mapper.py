"""Map old dialogue events onto a new EDL without time-stretching."""

from __future__ import annotations

from dataclasses import dataclass
from pathlib import Path
import re
from typing import Iterable

from .edl import EdlDocument, parse_edl
from .models import (
    AudioSegment,
    CrossfadeCandidate,
    DroppedSegment,
    EditEvent,
    Interval,
    MigrationIssue,
    MigrationPlan,
    MigratedSegment,
)
from .segments import AudioDocument, load_audio_segments
from .timecode import TimecodeRate


@dataclass(frozen=True)
class MappingPiece:
    source: Interval
    record: Interval
    event_no: int


def _basename(value: str) -> str:
    return re.split(r"[/\\]", value.strip().strip('"'))[-1]


def _keys(value: str) -> set[str]:
    if not value:
        return set()
    name = _basename(value)
    stem = name.rsplit(".", 1)[0] if "." in name else name
    result = {name, stem}
    normalized = set()
    for item in result:
        key = re.sub(r"[^A-Z0-9]", "", item.upper())
        if key:
            normalized.add(key)
    return normalized


class SourceIndex:
    """Match audio events to EDL clips by reel, clip name, or source file."""

    def __init__(self, events: Iterable[EditEvent]) -> None:
        self._by_key: dict[str, list[EditEvent]] = {}
        self._events = list(events)
        for event in self._events:
            keys: set[str] = set()
            for value in (event.reel, event.clip_name, event.source_file):
                keys.update(_keys(value))
            for key in keys:
                bucket = self._by_key.setdefault(key, [])
                if event not in bucket:
                    bucket.append(event)

    def candidates(self, segment: AudioSegment) -> list[EditEvent]:
        reel_hits: list[EditEvent] = []
        name_hits: list[EditEvent] = []
        for key in _keys(segment.reel):
            reel_hits.extend(self._by_key.get(key, []))
        for key in _keys(segment.name):
            name_hits.extend(self._by_key.get(key, []))
        reel_hits = list(dict.fromkeys(reel_hits))
        name_hits = list(dict.fromkeys(name_hits))

        if reel_hits and name_hits:
            intersection = [event for event in reel_hits if event in name_hits]
            if intersection:
                return intersection
            if _keys(segment.reel) & {"AX", "AUX", "A"}:
                return name_hits
            return list(dict.fromkeys(reel_hits + name_hits))
        return reel_hits or name_hits


def _mapping_pieces(
    interval: Interval, candidates: list[EditEvent]
) -> tuple[list[MappingPiece], list[EditEvent]]:
    pieces: list[MappingPiece] = []
    unsupported: list[EditEvent] = []
    seen: set[tuple[int, int, int, int]] = set()
    for event in candidates:
        overlap = interval.overlap(event.source_interval)
        if overlap is None:
            continue
        if event.is_speed_edit:
            unsupported.append(event)
            continue
        record_begin = event.record_in + (overlap.begin - event.source_in)
        record_end = record_begin + overlap.duration
        key = (overlap.begin, overlap.end, record_begin, record_end)
        if key in seen:
            continue
        seen.add(key)
        pieces.append(
            MappingPiece(
                source=overlap,
                record=Interval(record_begin, record_end),
                event_no=event.event_no,
            )
        )
    return pieces, unsupported


def _ambiguous_source_regions(pieces: list[MappingPiece]) -> list[Interval]:
    """Return source regions covered by more than one distinct record mapping."""
    boundaries = sorted({p.source.begin for p in pieces} | {p.source.end for p in pieces})
    ambiguous: list[Interval] = []
    for begin, end in zip(boundaries, boundaries[1:]):
        active = [piece for piece in pieces if piece.source.intersects(Interval(begin, end))]
        starts = {
            piece.record.begin + (begin - piece.source.begin) for piece in active
        }
        if len(starts) > 1:
            if ambiguous and ambiguous[-1].end == begin:
                ambiguous[-1] = Interval(ambiguous[-1].begin, end)
            else:
                ambiguous.append(Interval(begin, end))
    return ambiguous


def _merge_pieces(pieces: list[MappingPiece]) -> list[MappingPiece]:
    ordered = sorted(pieces, key=lambda piece: (piece.source.begin, piece.record.begin))
    merged: list[MappingPiece] = []
    for piece in ordered:
        if not merged:
            merged.append(piece)
            continue
        previous = merged[-1]
        if (
            previous.source.end == piece.source.begin
            and previous.record.end == piece.record.begin
        ):
            merged[-1] = MappingPiece(
                source=Interval(previous.source.begin, piece.source.end),
                record=Interval(previous.record.begin, piece.record.end),
                event_no=previous.event_no,
            )
        else:
            merged.append(piece)
    return merged


def _internal_gaps(interval: Interval, pieces: list[MappingPiece]) -> list[Interval]:
    if len(pieces) < 2:
        return []
    ordered = sorted(pieces, key=lambda piece: piece.source.begin)
    gaps: list[Interval] = []
    for previous, current in zip(ordered, ordered[1:]):
        if previous.source.end < current.source.begin:
            gaps.append(Interval(previous.source.end, current.source.begin))
    return gaps


def _is_aux_reel(reel: str) -> bool:
    return bool(_keys(reel) & {"AX", "AUX"})


def _new_segment_id(origin_id: str, index: int, count: int) -> str:
    return origin_id if count == 1 else f"{origin_id}#{index + 1}"


def _issue_key(issue: MigrationIssue) -> tuple:
    return (
        issue.code,
        issue.segment_id,
        issue.source,
        issue.old_record,
        issue.new_record,
        issue.details.get("other_segment_id", ""),
    )


class MigrationBuilder:
    def __init__(
        self,
        edl: EdlDocument,
        audio: AudioDocument,
        tracks: list[str] | None = None,
    ) -> None:
        self.edl = edl
        self.audio = audio
        self.picture_events = edl.picture_events(tracks)
        self.index = SourceIndex(self.picture_events)
        self._event_by_no = {event.event_no: event for event in self.picture_events}
        self.plan = MigrationPlan(
            rate=edl.rate,
            picture_start=min(event.record_in for event in self.picture_events),
            picture_end=max(event.record_out for event in self.picture_events),
        )
        self._segments_by_origin: dict[str, list[MigratedSegment]] = {}
        self._issue_keys: set[tuple] = set()

    def add_issue(self, issue: MigrationIssue) -> None:
        key = _issue_key(issue)
        if key in self._issue_keys:
            return
        self._issue_keys.add(key)
        self.plan.issues.append(issue)

    def build(self) -> MigrationPlan:
        for segment in sorted(self.audio.segments, key=lambda item: item.id):
            self._migrate_segment(segment)
        self._crossfade_review()
        self._finalize_statuses()
        self.plan.segments.sort(key=lambda segment: (segment.record.begin, segment.id))
        self.plan.issues.sort(
            key=lambda issue: (
                {"error": 0, "warning": 1, "info": 2}.get(issue.severity, 9),
                issue.code,
                issue.segment_id,
            )
        )
        return self.plan

    def _migrate_segment(self, segment: AudioSegment) -> None:
        source = segment.source_interval
        old_record = segment.record_interval
        if source is None:
            self.plan.dropped.append(
                DroppedSegment(
                    id=segment.id,
                    name=segment.name,
                    reason="missing_source_reference",
                    message="No source IN/OUT; cannot create a frame-accurate map.",
                    old_record=old_record,
                )
            )
            self.add_issue(
                MigrationIssue(
                    code="RERECORD_SOURCE_REFERENCE_REQUIRED",
                    severity="error",
                    action="rerecord",
                    message=(
                        "The audio event has no source timecodes. Provide them or "
                        "rerecord/reconform this event manually."
                    ),
                    segment_id=segment.id,
                    old_record=old_record,
                )
            )
            return

        candidates = self.index.candidates(segment)
        pieces, speed_edits = _mapping_pieces(source, candidates)
        if not candidates:
            self.plan.dropped.append(
                DroppedSegment(
                    id=segment.id,
                    name=segment.name,
                    reason="source_reel_not_found",
                    message="No EDL clip matches the audio event's reel or clip name.",
                    source=source,
                    old_record=old_record,
                )
            )
            self.add_issue(
                MigrationIssue(
                    code="RERECORD_SOURCE_NOT_IN_NEW_EDL",
                    severity="error",
                    action="rerecord",
                    message="Source clip is absent from the new EDL.",
                    segment_id=segment.id,
                    source=source,
                    old_record=old_record,
                )
            )
            return
        if not pieces:
            reason = "speed_edit_only" if speed_edits else "source_not_in_new_cut"
            message = (
                "The only matching EDL events use speed changes; no 1:1 map exists."
                if speed_edits
                else "None of the event's source range survives in the new cut."
            )
            self.plan.dropped.append(
                DroppedSegment(
                    id=segment.id,
                    name=segment.name,
                    reason=reason,
                    message=message,
                    source=source,
                    old_record=old_record,
                )
            )
            self.add_issue(
                MigrationIssue(
                    code=(
                        "REMIX_SPEED_EDIT_UNSUPPORTED"
                        if speed_edits
                        else "DROPPED_SOURCE_NOT_IN_NEW_CUT"
                    ),
                    severity="error" if speed_edits else "warning",
                    action="remix" if speed_edits else "review",
                    message=message,
                    segment_id=segment.id,
                    source=source,
                    old_record=old_record,
                    edl_events=[event.event_no for event in speed_edits],
                )
            )
            return

        ambiguous = _ambiguous_source_regions(pieces)
        if ambiguous:
            self.plan.dropped.append(
                DroppedSegment(
                    id=segment.id,
                    name=segment.name,
                    reason="ambiguous_source_reuse",
                    message=(
                        "The same source range is used at multiple new timeline "
                        "positions; migration requires an editorial choice."
                    ),
                    source=source,
                    old_record=old_record,
                )
            )
            self.add_issue(
                MigrationIssue(
                    code="REVIEW_AMBIGUOUS_SOURCE_REUSE",
                    severity="warning",
                    action="review",
                    message=(
                        "Source media is reused in the new cut. Choose the intended "
                        "take before remixing."
                    ),
                    segment_id=segment.id,
                    source=source,
                    old_record=old_record,
                    details={
                        "ambiguous_regions": [
                            {
                                "source_in": self.edl.rate.format(region.begin),
                                "source_out": self.edl.rate.format(region.end),
                            }
                            for region in ambiguous
                        ]
                    },
                )
            )
            return

        runs = _merge_pieces(pieces)
        if speed_edits:
            self.add_issue(
                MigrationIssue(
                    code="REMIX_SPEED_EDIT_IGNORED",
                    severity="error",
                    action="remix",
                    message=(
                        "A matching EDL event has a speed change. Only constant-speed "
                        "source ranges were mapped; remix the affected portion."
                    ),
                    segment_id=segment.id,
                    source=source,
                    old_record=old_record,
                    edl_events=sorted({event.event_no for event in speed_edits}),
                )
            )

        run_ids: list[str] = []
        for index, run in enumerate(runs):
            new_id = _new_segment_id(segment.id, index, len(runs))
            event_nos = sorted(
                {
                    piece.event_no
                    for piece in pieces
                    if piece.source.intersects(run.source)
                }
            )
            matched_events = [
                self._event_by_no[number]
                for number in event_nos
                if number in self._event_by_no
            ]
            reel = segment.reel.strip()
            if matched_events:
                edl_reel = matched_events[0].reel.strip()
                if edl_reel and not _is_aux_reel(edl_reel):
                    reel = edl_reel
                elif not reel or _is_aux_reel(reel):
                    reel = edl_reel or reel
            trimmed = run.source.begin > source.begin or run.source.end < source.end
            migrated = MigratedSegment(
                id=new_id,
                origin_id=segment.id,
                name=segment.name,
                reel=reel,
                track=segment.track or "A",
                old_record=old_record,
                source=run.source,
                record=run.record,
                edl_events=event_nos,
                status="trimmed" if trimmed else "migrated",
                notes=segment.notes,
            )
            errors = migrated.validate()
            if errors:
                raise ValueError(f"{new_id}: {'; '.join(errors)}")
            self.plan.segments.append(migrated)
            run_ids.append(new_id)
        self._segments_by_origin[segment.id] = [
            item for item in self.plan.segments if item.origin_id == segment.id
        ]

        if len(run_ids) > 1:
            self.add_issue(
                MigrationIssue(
                    code="REMIX_SPLIT_ACROSS_RECUT",
                    severity="warning",
                    action="remix",
                    message=(
                        "One dialogue event maps to multiple new timeline regions. "
                        "Rebuild the edit and check room-tone continuity."
                    ),
                    segment_id=run_ids[0],
                    source=source,
                    old_record=old_record,
                    details={"new_segment_ids": run_ids},
                )
            )
            records_in_source_order = [run.record.begin for run in runs]
            if records_in_source_order != sorted(records_in_source_order):
                self.add_issue(
                    MigrationIssue(
                        code="REMIX_SOURCE_RUNS_REORDERED",
                        severity="warning",
                        action="remix",
                        message=(
                            "Source-contiguous portions land out of order on the new "
                            "record timeline."
                        ),
                        segment_id=run_ids[0],
                        source=source,
                        old_record=old_record,
                        details={"new_segment_ids": run_ids},
                    )
                )

        coverage_in = runs[0].source.begin
        coverage_out = runs[-1].source.end
        internal_gaps = _internal_gaps(source, runs)
        if coverage_in > source.begin or coverage_out < source.end:
            details: dict[str, object] = {}
            if coverage_in > source.begin:
                details["head_trim_frames"] = coverage_in - source.begin
            if coverage_out < source.end:
                details["tail_trim_frames"] = source.end - coverage_out
            self.add_issue(
                MigrationIssue(
                    code="TRIM_AT_NEW_EDIT_BOUNDARY",
                    severity="info",
                    action="review",
                    message="The new cut uses less source than the old dialogue event.",
                    segment_id=run_ids[0],
                    source=source,
                    old_record=old_record,
                    new_record=runs[0].record,
                    details=details,
                )
            )

        for gap in internal_gaps:
            self.add_issue(
                MigrationIssue(
                    code="RERECORD_SOURCE_GAP",
                    severity="error",
                    action="rerecord",
                    message=(
                        "The event's source is interrupted inside the new cut; the "
                        "missing section cannot be reconstructed by stretching."
                    ),
                    segment_id=run_ids[0],
                    source=gap,
                    old_record=old_record,
                    details={"new_segment_ids": run_ids},
                )
            )

        if segment.has_fade:
            self.add_issue(
                MigrationIssue(
                    code="REMIX_LEGACY_FADE_OR_CROSSFADE",
                    severity="warning",
                    action="remix",
                    message=(
                        "Old record-based fade/crossfade timing is not copied. "
                        "Rebuild it at the new edit point."
                    ),
                    segment_id=run_ids[0],
                    source=source,
                    old_record=old_record,
                    details={
                        "fade_in_frames": segment.fade_in_frames,
                        "fade_out_frames": segment.fade_out_frames,
                        "crossfade_in": segment.crossfade_in,
                        "crossfade_out": segment.crossfade_out,
                    },
                )
            )

        if old_record is not None and old_record.duration != source.duration:
            self.add_issue(
                MigrationIssue(
                    code="REVIEW_OLD_REFERENCE_DURATION_MISMATCH",
                    severity="warning",
                    action="review",
                    message=(
                        "Old record duration differs from the source duration; check "
                        "for a playlist speed or a stale reference."
                    ),
                    segment_id=run_ids[0],
                    source=source,
                    old_record=old_record,
                    new_record=runs[0].record,
                    details={
                        "source_duration_frames": source.duration,
                        "old_record_duration_frames": old_record.duration,
                    },
                )
            )

    def _legacy_crossfade_pairs(self) -> list[tuple[AudioSegment, AudioSegment, int]]:
        timed = [
            (segment.record_interval, segment)
            for segment in self.audio.segments
            if segment.record_interval is not None
        ]
        timed.sort(key=lambda item: item[0].begin)
        pairs: list[tuple[AudioSegment, AudioSegment, int]] = []
        for index, (left_interval, left) in enumerate(timed):
            for right_interval, right in timed[index + 1 :]:
                overlap = left_interval.overlap(right_interval)
                if overlap is not None:
                    pairs.append((left, right, overlap.duration))
                    continue
                gap = right_interval.begin - left_interval.end
                if gap <= 1 and (
                    left.fade_out_frames > 0 or right.fade_in_frames > 0
                ):
                    duration = max(left.fade_out_frames, right.fade_in_frames)
                    pairs.append((left, right, duration))
                if right_interval.begin >= left_interval.end:
                    break
        return pairs

    def _crossfade_review(self) -> None:
        for left, right, old_duration in self._legacy_crossfade_pairs():
            old_left = left.record_interval
            old_right = right.record_interval
            if not left.has_fade and not right.has_fade:
                for segment, other in ((left, right), (right, left)):
                    self.add_issue(
                        MigrationIssue(
                            code="REMIX_LEGACY_CROSSFADE_PAIR",
                            severity="warning",
                            action="remix",
                            message=(
                                "The old mix contains a crossfade. Its record-based "
                                "overlap is not carried into the new sequence."
                            ),
                            segment_id=segment.id,
                            old_record=segment.record_interval,
                            details={
                                "other_segment_id": other.id,
                                "old_overlap_frames": old_duration,
                            },
                        )
                    )

            left_segments = self._segments_by_origin.get(left.id, [])
            right_segments = self._segments_by_origin.get(right.id, [])
            if len(left_segments) != 1 or len(right_segments) != 1:
                continue
            first = left_segments[0]
            second = right_segments[0]
            if first.record.end == second.record.begin:
                new_left, new_right = first, second
            elif second.record.end == first.record.begin:
                new_left, new_right = second, first
            else:
                continue
            duration = max(
                old_duration, left.fade_out_frames, right.fade_in_frames
            )
            duration = min(duration, new_left.record.duration, new_right.record.duration)
            if duration <= 0:
                continue
            self.plan.crossfades.append(
                CrossfadeCandidate(
                    left_segment_id=new_left.id,
                    right_segment_id=new_right.id,
                    record_in=new_right.record.begin,
                    record_out=new_right.record.begin + duration,
                    duration_frames=duration,
                    source=(
                        f"old overlap {old_duration} frames "
                        f"({self.edl.rate.format(old_left.begin)} -> "
                        f"{self.edl.rate.format(old_right.begin)}); "
                        "re-anchor at new cut"
                    ),
                )
            )

    def _finalize_statuses(self) -> None:
        by_origin: dict[str, list[MigrationIssue]] = {}
        segment_by_id = {segment.id: segment for segment in self.plan.segments}
        for issue in self.plan.issues:
            segment = segment_by_id.get(issue.segment_id)
            if segment is not None:
                by_origin.setdefault(segment.origin_id, []).append(issue)

        for segment in self.plan.segments:
            issues = by_origin.get(segment.origin_id, [])
            actions = {issue.action for issue in issues}
            if "rerecord" in actions:
                segment.status = "needs_rerecord"
            elif "remix" in actions:
                segment.status = "needs_remix"
            elif "review" in actions:
                segment.status = "review"
            segment.issue_codes = sorted({issue.code for issue in issues})


def build_plan(
    edl_path: str | Path,
    audio_path: str | Path,
    fps: int = 25,
    drop_frame: bool | None = None,
    tracks: list[str] | None = None,
) -> MigrationPlan:
    edl = parse_edl(edl_path, fps=fps, drop_frame=drop_frame)
    audio = load_audio_segments(audio_path, edl.rate)
    builder = MigrationBuilder(edl, audio, tracks=tracks)
    plan = builder.build()
    plan.source_edl = str(edl_path)
    plan.audio_source = str(audio_path)
    return plan
