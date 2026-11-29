"""Integer-frame timecode parsing, formatting, and duration handling."""

from __future__ import annotations

from dataclasses import dataclass
import re


_TC_RE = re.compile(
    r"^\s*(?P<hh>\d{1,3})[:;](?P<mm>\d{2})[:;](?P<ss>\d{2})[:;](?P<ff>\d{2,3})\s*$"
)
_DURATION_RE = re.compile(r"^\s*(?P<sign>-)?(?P<frames>\d+)\s*(?:f|fr|frames?)?\s*$", re.I)


@dataclass(frozen=True)
class TimecodeRate:
    """A nominal integer rate plus an optional drop-frame flag.

    Fractional rates are represented by their nominal integer timecode rate
    (24 for 23.976, 30 for 29.97, 60 for 59.94).
    """

    fps: int = 25
    drop_frame: bool = False

    def __post_init__(self) -> None:
        if self.fps not in {23, 24, 25, 30, 48, 50, 60}:
            raise ValueError(f"unsupported timecode rate: {self.fps}")
        if self.drop_frame and self.fps not in {30, 60}:
            raise ValueError("drop-frame timecode is only supported at 30 or 60 fps")

    @property
    def separator(self) -> str:
        return ";" if self.drop_frame else ":"

    @property
    def drop_frames_per_minute(self) -> int:
        return 2 if self.fps == 30 else 4 if self.fps == 60 else 0

    def parse(self, value: str | int | float | None) -> int | None:
        if value is None or value == "":
            return None
        if isinstance(value, bool):
            raise ValueError("boolean is not a timecode")
        if isinstance(value, (int, float)):
            if int(value) != value or value < 0:
                raise ValueError(f"invalid frame number: {value!r}")
            return int(value)

        text = str(value).strip()
        match = _TC_RE.match(text)
        if not match:
            frame_match = _DURATION_RE.match(text)
            if frame_match:
                frames = int(frame_match.group("frames"))
                return -frames if frame_match.group("sign") else frames
            raise ValueError(f"invalid timecode: {text!r}")

        hh = int(match.group("hh"))
        mm = int(match.group("mm"))
        ss = int(match.group("ss"))
        ff = int(match.group("ff"))
        if mm >= 60 or ss >= 60 or ff >= self.fps:
            raise ValueError(f"timecode out of range at {self.fps} fps: {text!r}")
        if not self.drop_frame and text[-3] == ";":
            raise ValueError(
                f"drop-frame timecode {text!r} given but rate is non-drop"
            )
        if (
            self.drop_frame
            and ss == 0
            and mm % 10 != 0
            and ff < self.drop_frames_per_minute
        ):
            raise ValueError(f"non-existent drop-frame timecode: {text!r}")

        total_minutes = hh * 60 + mm
        frames = (hh * 3600 + mm * 60 + ss) * self.fps + ff
        if self.drop_frame:
            dropped = self.drop_frames_per_minute * (
                total_minutes - total_minutes // 10
            )
            frames -= dropped
        return frames

    def format(self, frames: int) -> str:
        if frames < 0:
            raise ValueError("cannot format a negative timecode")
        value = frames
        if self.drop_frame:
            drop = self.drop_frames_per_minute
            frames_per_minute = self.fps * 60 - drop
            frames_per_10_minutes = self.fps * 60 * 10 - drop * 9
            ten_minute_blocks, remainder = divmod(value, frames_per_10_minutes)
            value += drop * 9 * ten_minute_blocks
            if remainder >= drop:
                value += drop * ((remainder - drop) // frames_per_minute)

        ff = value % self.fps
        total_seconds = value // self.fps
        ss = total_seconds % 60
        mm = (total_seconds // 60) % 60
        hh = total_seconds // 3600
        return f"{hh:02d}:{mm:02d}:{ss:02d}{self.separator}{ff:02d}"

    def duration(self, value: str | int | None) -> int:
        frames = self.parse(value)
        if frames is None or frames < 0:
            raise ValueError(f"invalid duration: {value!r}")
        return frames


def parse_duration_frames(
    value: str | int | float | None, rate: TimecodeRate
) -> int:
    """Parse a frame count or a duration expressed as HH:MM:SS:FF."""
    return rate.duration(value)
