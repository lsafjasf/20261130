"""CMX 3600 EDL parsing with frame-accurate source/record events."""

from __future__ import annotations

from dataclasses import dataclass, field, replace
from pathlib import Path
import re

from .models import EditEvent
from .timecode import TimecodeRate


class EdlParseError(ValueError):
    """Raised when an EDL event line cannot be interpreted safely."""

    def __init__(self, message: str, line_no: int | None = None) -> None:
        self.line_no = line_no
        prefix = f"line {line_no}: " if line_no else ""
        super().__init__(prefix + message)


@dataclass
class EdlDocument:
    rate: TimecodeRate
    events: list[EditEvent] = field(default_factory=list)
    title: str = ""
    warnings: list[str] = field(default_factory=list)

    def picture_events(self, tracks: list[str] | None = None) -> list[EditEvent]:
        if tracks:
            wanted = {track.strip().upper() for track in tracks if track.strip()}
            selected = [
                event for event in self.events if event.track.upper() in wanted
            ]
            if not selected:
                raise EdlParseError(
                    f"no EDL events on requested track(s): {', '.join(sorted(wanted))}"
                )
            return sorted(selected, key=lambda event: (event.record_in, event.event_no))

        video = [event for event in self.events if event.track.upper().startswith("V")]
        if video:
            tracks_present = sorted({event.track.upper() for event in video})
            primary = "V" if "V" in tracks_present else tracks_present[0]
            return sorted(
                (event for event in video if event.track.upper() == primary),
                key=lambda event: (event.record_in, event.event_no),
            )

        return sorted(
            self.events, key=lambda event: (event.record_in, event.event_no)
        )


_EVENT_RE = re.compile(
    r"^\s*(?P<event>\d+)\s+"
    r"(?P<reel>\S+)\s+"
    r"(?P<track>\S+)\s+"
    r"(?P<transition>\S+)\s+"
    r"(?P<rest>.+?)\s*$"
)
_TC_TOKEN_RE = re.compile(r"^\d+:\d{2}:\d{2}[:;]\d{2,3}$")


def _clip_metadata(line: str) -> tuple[str, str]:
    match = re.match(
        r"^\*\s*(FROM CLIP NAME|CLIP NAME|SOURCE FILE)\s*:\s*(.*?)\s*$",
        line,
        re.I,
    )
    if not match:
        return "", ""
    key = match.group(1).upper()
    value = match.group(2).strip().strip('"')
    if key == "SOURCE FILE":
        return "", value
    return value, ""


def parse_edl(
    path: str | Path,
    fps: int = 25,
    drop_frame: bool | None = None,
) -> EdlDocument:
    path = Path(path)
    try:
        text = path.read_text(encoding="utf-8-sig")
    except UnicodeDecodeError:
        text = path.read_text(encoding="latin-1")

    fcm_drop: bool | None = None
    for raw_line in text.splitlines():
        upper = raw_line.strip().upper()
        if upper.startswith("FCM:"):
            if "NON-DROP" in upper:
                fcm_drop = False
            elif "DROP" in upper:
                fcm_drop = True
    if drop_frame is None:
        drop_frame = fcm_drop
    if drop_frame is None:
        drop_frame = bool(re.search(r"\d{2}:\d{2}:\d{2};\d{2,3}", text))
    rate = TimecodeRate(fps=fps, drop_frame=drop_frame)

    document = EdlDocument(rate=rate)
    last_event: EditEvent | None = None
    for line_no, raw_line in enumerate(text.splitlines(), start=1):
        line = raw_line.rstrip("\r\n")
        stripped = line.strip()
        if not stripped:
            continue
        if stripped.upper().startswith("TITLE:"):
            document.title = stripped.split(":", 1)[1].strip()
            continue
        if stripped.upper().startswith(("FCM:", "AUD", "EFFECT NAME")):
            continue
        if stripped.startswith("*"):
            name, source_file = _clip_metadata(stripped)
            if last_event is not None and (name or source_file):
                if name and not last_event.clip_name:
                    last_event = replace(last_event, clip_name=name)
                if source_file and not last_event.source_file:
                    last_event = replace(last_event, source_file=source_file)
                document.events[-1] = last_event
            continue

        match = _EVENT_RE.match(line)
        if not match:
            document.warnings.append(f"line {line_no}: ignored non-event line")
            continue

        tokens = match.group("rest").split()
        transition = match.group("transition").upper()
        transition_frames = 0
        if len(tokens) == 5:
            try:
                transition_frames = int(tokens[0])
            except ValueError as exc:
                raise EdlParseError(
                    "transition duration must be an integer frame count", line_no
                ) from exc
            tokens = tokens[1:]
        if len(tokens) != 4 or not all(_TC_TOKEN_RE.match(token) for token in tokens):
            raise EdlParseError(
                "expected transition duration (optional) and four timecodes", line_no
            )

        try:
            source_in, source_out, record_in, record_out = (
                rate.parse(token) for token in tokens
            )
        except ValueError as exc:
            raise EdlParseError(str(exc), line_no) from exc
        try:
            event_no = int(match.group("event"))
        except ValueError as exc:
            raise EdlParseError("event number must be an integer", line_no) from exc

        event = EditEvent(
            event_no=event_no,
            reel=match.group("reel").strip(),
            track=match.group("track").strip().upper(),
            transition=transition,
            transition_frames=transition_frames,
            source_in=source_in,
            source_out=source_out,
            record_in=record_in,
            record_out=record_out,
            line_no=line_no,
        )
        errors = event.validate()
        if errors:
            raise EdlParseError("; ".join(errors), line_no)
        if event.is_speed_edit:
            document.warnings.append(
                f"line {line_no}: source and record durations differ; "
                "this speed effect cannot be migrated without remix"
            )
        if transition not in {"C", "CUT", ""} and transition_frames == 0:
            document.warnings.append(
                f"line {line_no}: transition {transition} has no duration"
            )
        document.events.append(event)
        last_event = event

    if not document.events:
        raise EdlParseError(f"no EDL events found in {path}")

    document.warnings.extend(_record_overlap_warnings(document.events))
    return document


def _record_overlap_warnings(events: list[EditEvent]) -> list[str]:
    warnings: list[str] = []
    by_track: dict[str, list[EditEvent]] = {}
    for event in events:
        by_track.setdefault(event.track, []).append(event)
    for track, track_events in by_track.items():
        ordered = sorted(track_events, key=lambda event: event.record_in)
        for previous, current in zip(ordered, ordered[1:]):
            if previous.record_out > current.record_in:
                warnings.append(
                    f"track {track}: events {previous.event_no} and "
                    f"{current.event_no} overlap on the record timeline"
                )
    return warnings
