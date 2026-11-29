"""Load dialogue events from CSV, JSON, or JSON Lines."""

from __future__ import annotations

from dataclasses import dataclass
import csv
import json
from pathlib import Path
from typing import Any, Iterable

from .models import AudioSegment
from .timecode import TimecodeRate


class SegmentParseError(ValueError):
    """Raised when an audio segment cannot be read without guessing."""


@dataclass
class AudioDocument:
    segments: list[AudioSegment]
    warnings: list[str]


_ALIASES: dict[str, tuple[str, ...]] = {
    "id": (
        "id",
        "event_id",
        "segment_id",
        "audio_event_id",
        "clip_id",
        "cue_id",
    ),
    "name": (
        "name",
        "clip_name",
        "event_name",
        "segment_name",
        "shot_name",
        "clip",
        "description",
    ),
    "reel": (
        "reel",
        "source_reel",
        "clip_reel",
        "reel_name",
        "tape",
        "source",
        "media",
        "source_file",
        "file",
    ),
    "source_in": (
        "source_in",
        "src_in",
        "source_tc_in",
        "source_timecode_in",
        "source_start",
        "source_in_tc",
        "src_start",
    ),
    "source_out": (
        "source_out",
        "src_out",
        "source_tc_out",
        "source_timecode_out",
        "source_end",
        "source_out_tc",
        "src_end",
    ),
    "record_in": (
        "record_in",
        "rec_in",
        "record_tc_in",
        "record_start",
        "timeline_in",
        "timeline_start",
        "old_record_in",
        "old_in",
        "start",
        "old_timeline_in",
    ),
    "record_out": (
        "record_out",
        "rec_out",
        "record_tc_out",
        "record_end",
        "timeline_out",
        "timeline_end",
        "old_record_out",
        "old_out",
        "end",
        "old_timeline_out",
    ),
    "track": ("track", "audio_track", "channel"),
    "fade_in_frames": (
        "fade_in_frames",
        "fade_in",
        "fade_in_duration",
        "fade_in_frames_duration",
    ),
    "fade_out_frames": (
        "fade_out_frames",
        "fade_out",
        "fade_out_duration",
        "fade_out_frames_duration",
    ),
    "crossfade_in": ("crossfade_in", "xfade_in", "is_crossfade_in"),
    "crossfade_out": ("crossfade_out", "xfade_out", "is_crossfade_out"),
    "notes": ("notes", "note", "comment", "comments"),
}


def _normal_key(value: str) -> str:
    return "_".join(value.strip().lower().replace("-", " ").split())


def _canonical_row(row: dict[str, Any]) -> dict[str, Any]:
    normalized = {_normal_key(str(key)): value for key, value in row.items() if key}
    result: dict[str, Any] = {}
    for field, aliases in _ALIASES.items():
        for alias in aliases:
            if alias in normalized and normalized[alias] not in (None, ""):
                result[field] = normalized[alias]
                break
    return result


def _as_bool(value: Any, field: str) -> bool:
    if isinstance(value, bool):
        return value
    if isinstance(value, (int, float)):
        return value != 0
    text = str(value).strip().lower()
    if text in {"1", "true", "yes", "y", "on", "x"}:
        return True
    if text in {"", "0", "false", "no", "n", "off"}:
        return False
    raise ValueError(f"{field} must be a boolean, got {value!r}")


def _parse_optional_tc(
    value: Any, field: str, rate: TimecodeRate, row_no: int
) -> int | None:
    if value is None or value == "":
        return None
    try:
        return rate.parse(str(value))
    except ValueError as exc:
        raise SegmentParseError(f"row {row_no}: invalid {field}: {value!r}") from exc


def _parse_fade(value: Any, field: str, rate: TimecodeRate, row_no: int) -> int:
    if value is None or value == "":
        return 0
    if isinstance(value, bool):
        return 0
    try:
        return rate.duration(str(value))
    except ValueError as exc:
        raise SegmentParseError(
            f"row {row_no}: invalid {field} duration: {value!r}"
        ) from exc


def _make_segment(
    row: dict[str, Any], rate: TimecodeRate, row_no: int, generated_id: str
) -> AudioSegment:
    data = _canonical_row(row)
    segment_id = str(data.get("id", "")).strip() or generated_id
    if not segment_id:
        raise SegmentParseError(f"row {row_no}: segment id is empty")
    source_in = _parse_optional_tc(data.get("source_in"), "source_in", rate, row_no)
    source_out = _parse_optional_tc(data.get("source_out"), "source_out", rate, row_no)
    record_in = _parse_optional_tc(data.get("record_in"), "record_in", rate, row_no)
    record_out = _parse_optional_tc(data.get("record_out"), "record_out", rate, row_no)
    if (source_in is None) != (source_out is None):
        raise SegmentParseError(
            f"row {row_no}: source_in and source_out must be provided together"
        )
    if (record_in is None) != (record_out is None):
        raise SegmentParseError(
            f"row {row_no}: record_in and record_out must be provided together"
        )

    fade_in = _parse_fade(
        data.get("fade_in_frames"), "fade_in_frames", rate, row_no
    )
    fade_out = _parse_fade(
        data.get("fade_out_frames"), "fade_out_frames", rate, row_no
    )
    crossfade_in = False
    crossfade_out = False
    if "crossfade_in" in data:
        value = data["crossfade_in"]
        try:
            crossfade_in = _as_bool(value, "crossfade_in")
        except ValueError:
            fade_in = _parse_fade(value, "crossfade_in", rate, row_no)
            if fade_in <= 0:
                raise SegmentParseError(
                    f"row {row_no}: invalid crossfade_in value: {value!r}"
                )
            crossfade_in = True
        if crossfade_in and fade_in == 0:
            fade_in = _parse_fade(value, "crossfade_in", rate, row_no)
    if "crossfade_out" in data:
        value = data["crossfade_out"]
        try:
            crossfade_out = _as_bool(value, "crossfade_out")
        except ValueError:
            fade_out = _parse_fade(value, "crossfade_out", rate, row_no)
            if fade_out <= 0:
                raise SegmentParseError(
                    f"row {row_no}: invalid crossfade_out value: {value!r}"
                )
            crossfade_out = True
        if crossfade_out and fade_out == 0:
            fade_out = _parse_fade(value, "crossfade_out", rate, row_no)

    return AudioSegment(
        id=segment_id,
        reel=str(data.get("reel", "")).strip(),
        source_in=source_in,
        source_out=source_out,
        record_in=record_in,
        record_out=record_out,
        name=str(data.get("name", "")).strip(),
        track=str(data.get("track", "")).strip(),
        fade_in_frames=fade_in,
        fade_out_frames=fade_out,
        crossfade_in=crossfade_in,
        crossfade_out=crossfade_out,
        notes=str(data.get("notes", "")).strip(),
    )


def _load_json_rows(path: Path) -> list[dict[str, Any]]:
    try:
        payload = json.loads(path.read_text(encoding="utf-8-sig"))
    except json.JSONDecodeError as exc:
        raise SegmentParseError(f"invalid JSON in {path}: {exc}") from exc

    if isinstance(payload, list):
        rows = payload
    elif isinstance(payload, dict):
        rows = None
        for key in ("segments", "audio_segments", "events", "clips"):
            if isinstance(payload.get(key), list):
                rows = payload[key]
                break
        if rows is None:
            raise SegmentParseError(
                "JSON object must contain a segments, audio_segments, events, "
                "or clips array"
            )
    else:
        raise SegmentParseError("JSON root must be an array or object")
    if not all(isinstance(row, dict) for row in rows):
        raise SegmentParseError("every audio segment must be a JSON object")
    return rows


def _load_jsonl_rows(path: Path) -> list[dict[str, Any]]:
    rows: list[dict[str, Any]] = []
    for line_no, line in enumerate(
        path.read_text(encoding="utf-8-sig").splitlines(), start=1
    ):
        if not line.strip():
            continue
        try:
            row = json.loads(line)
        except json.JSONDecodeError as exc:
            raise SegmentParseError(
                f"invalid JSON on line {line_no} of {path}: {exc}"
            ) from exc
        if not isinstance(row, dict):
            raise SegmentParseError(f"line {line_no}: expected a JSON object")
        rows.append(row)
    return rows


def _load_csv_rows(path: Path) -> list[dict[str, Any]]:
    try:
        text = path.read_text(encoding="utf-8-sig")
    except UnicodeDecodeError:
        text = path.read_text(encoding="latin-1")
    sample = text[:4096]
    try:
        dialect = csv.Sniffer().sniff(sample, delimiters=",;\t")
    except csv.Error:
        dialect = csv.excel
    return list(csv.DictReader(text.splitlines(), dialect=dialect))


def load_audio_segments(path: str | Path, rate: TimecodeRate) -> AudioDocument:
    path = Path(path)
    suffix = path.suffix.lower()
    if suffix == ".json":
        rows = _load_json_rows(path)
    elif suffix in {".jsonl", ".ndjson"}:
        rows = _load_jsonl_rows(path)
    elif suffix in {".csv", ".tsv", ".txt"}:
        rows = _load_csv_rows(path)
    else:
        raise SegmentParseError(
            f"unsupported audio segment format {suffix!r}; use CSV, JSON, or JSONL"
        )

    segments: list[AudioSegment] = []
    warnings: list[str] = []
    seen_ids: set[str] = set()
    for row_no, row in enumerate(rows, start=1):
        segment = _make_segment(row, rate, row_no, f"AUD{row_no:03d}")
        if segment.id in seen_ids:
            raise SegmentParseError(f"row {row_no}: duplicate segment id {segment.id!r}")
        seen_ids.add(segment.id)
        errors = segment.validate()
        if errors:
            raise SegmentParseError(f"row {row_no}: {'; '.join(errors)}")
        if segment.source_interval is None:
            warnings.append(
                f"{segment.id}: no source timecodes; event will require manual reference"
            )
        segments.append(segment)
    if not segments:
        raise SegmentParseError(f"no audio segments found in {path}")
    return AudioDocument(segments=segments, warnings=warnings)
