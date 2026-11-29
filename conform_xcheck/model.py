"""Canonical timeline model shared by all departments.

All departments speak different dialects (timecode, frame counts, sample
counts, cue times). Everything is normalized to rational frame positions
on a single program timeline so interface contracts can be checked.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from fractions import Fraction
from typing import Optional

# Canonical frame rates as exact rationals.
FPS_23976 = Fraction(24000, 1001)
FPS_24 = Fraction(24, 1)
FPS_25 = Fraction(25, 1)
FPS_2997 = Fraction(30000, 1001)
FPS_30 = Fraction(30, 1)

KNOWN_FPS = {
    "23.976": FPS_23976,
    "24": FPS_24,
    "25": FPS_25,
    "29.97": FPS_2997,
    "30": FPS_30,
}


def parse_fps(value) -> Fraction:
    """Parse an fps spec ('23.976', 24, 24000/1001) into a Fraction."""
    if isinstance(value, Fraction):
        return value
    if isinstance(value, (int, float)):
        value = str(value)
    if "/" in value:
        num, den = value.split("/")
        return Fraction(int(num), int(den))
    if value in KNOWN_FPS:
        return KNOWN_FPS[value]
    return Fraction(value).limit_denominator(1001)


def fps_label(fps: Fraction) -> str:
    for label, known in KNOWN_FPS.items():
        if known == fps:
            return label
    return f"{float(fps):.3f}"


def parse_timecode(tc: str, fps: Fraction) -> int:
    """Parse HH:MM:SS:FF (or HH:MM:SS.mmm) into a frame count."""
    parts = tc.replace(";", ":").split(":")
    if len(parts) == 4:
        hours, mins, secs, frames = (int(p) for p in parts)
    elif len(parts) == 3 and "." in parts[2]:
        hours, mins = int(parts[0]), int(parts[1])
        sec, frac = parts[2].split(".")
        secs = int(sec)
        frames = int(Fraction(int(frac), 10 ** len(frac)) * fps + Fraction(1, 2))
    else:
        raise ValueError(f"bad timecode: {tc!r}")
    nominal = int(fps + Fraction(1, 2))
    return ((hours * 60 + mins) * 60 + secs) * nominal + frames


def format_timecode(frames: int, fps: Fraction) -> str:
    nominal = int(fps + Fraction(1, 2))
    frames, ff = divmod(int(frames), nominal)
    frames, ss = divmod(frames, 60)
    hh, mm = divmod(frames, 60)
    return f"{hh:02d}:{mm:02d}:{ss:02d}:{ff:02d}"


def frames_to_seconds(frames: int, fps: Fraction) -> Fraction:
    return Fraction(frames, 1) / fps


@dataclass
class Event:
    """One canonical event on the program timeline."""

    dept: str            # edit | media | audio | subs | vfx
    kind: str            # cut | shot | clip | stem | cue | plate
    event_id: str
    rec_in: int          # program-timeline frame, inclusive
    rec_out: int         # program-timeline frame, exclusive
    fps: Fraction
    attrs: dict = field(default_factory=dict)

    @property
    def duration(self) -> int:
        return self.rec_out - self.rec_in


@dataclass
class DepartmentReport:
    """Parsed report from one department."""

    dept: str
    timeline_fps: Fraction
    events: list = field(default_factory=list)
    meta: dict = field(default_factory=dict)


@dataclass
class Divergence:
    """One interface-contract violation between departments."""

    check: str
    depts: tuple
    rec_in: int                 # program frame where divergence begins
    message: str
    root_cause: Optional[str] = None
    chain: list = field(default_factory=list)
