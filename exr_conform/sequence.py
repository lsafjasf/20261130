"""Sequence-level validation.

Scans EVERY frame of an EXR sequence (never just a preview), parses
each restricted header, and checks the declared AOV contract:
missing AOV channels, per-frame type drift, window changes and
frame-range gaps all block the conform.
"""

from __future__ import annotations

import os
import re
from dataclasses import dataclass, field

from .header import ExrHeaderError, parse_header
from .spec import AovSpec


@dataclass
class Issue:
    frame: object
    message: str

    def __str__(self):
        where = f"frame {self.frame}: " if self.frame is not None else ""
        return where + self.message


@dataclass
class SequenceReport:
    pattern: str
    frames_found: list = field(default_factory=list)
    missing_frames: list = field(default_factory=list)
    issues: list = field(default_factory=list)
    resolved: dict = field(default_factory=dict)

    @property
    def ok(self) -> bool:
        return not self.issues

    @property
    def frame_range(self):
        if not self.frames_found:
            return None
        return min(self.frames_found), max(self.frames_found)


def pattern_to_regex(pattern: str):
    """Convert 'shot.####.exr' or 'shot.%04d.exr' to a regex."""
    m = re.search(r"#+|%0?(\d*)d", pattern)
    if not m:
        raise ValueError(f"pattern {pattern!r} has no frame token (# or %d)")
    token = m.group(0)
    if token.startswith("#"):
        width = len(token)
    else:
        width = int(m.group(1) or "1")
    prefix, suffix = pattern[: m.start()], pattern[m.end() :]
    rx = re.compile(
        "^" + re.escape(prefix) + r"(-?\d{%d,})" % width + re.escape(suffix) + "$"
    )
    return rx


def find_sequence(pattern: str):
    """Return {frame_number: path} for every file matching pattern."""
    directory = os.path.dirname(pattern) or "."
    rx = pattern_to_regex(os.path.basename(pattern))
    found = {}
    for entry in sorted(os.listdir(directory)):
        m = rx.match(entry)
        if m:
            found[int(m.group(1))] = os.path.join(directory, entry)
    return found


def _resolve_aovs(header_channels, spec: AovSpec, frame: int, report):
    """Resolve each AOV slot against one frame's channels."""
    frame_resolved = {}
    for aov in spec.aovs:
        for slot in aov.channel_slots:
            picked = None
            for alt in slot:
                chan = header_channels.get(alt)
                if chan is not None:
                    picked = chan
                    break
            label = "/".join(slot)
            if picked is None:
                report.issues.append(
                    Issue(frame, f"AOV '{aov.name}' missing channel '{label}'")
                )
                continue
            if picked.pixel_type not in aov.allowed_types:
                report.issues.append(
                    Issue(
                        frame,
                        f"AOV '{aov.name}' channel '{picked.name}' has type "
                        f"'{picked.pixel_type}', allowed: "
                        f"{sorted(aov.allowed_types)}",
                    )
                )
                continue
            frame_resolved[(aov.name, label)] = (picked.name, picked.pixel_type)
    return frame_resolved


def validate_sequence(pattern: str, spec: AovSpec) -> SequenceReport:
    """Parse and validate every frame in the sequence."""
    report = SequenceReport(pattern=pattern)
    frames = find_sequence(pattern)
    if not frames:
        report.issues.append(Issue(None, f"no frames match {pattern!r}"))
        return report
    report.frames_found = sorted(frames)

    first, last = report.frames_found[0], report.frames_found[-1]
    report.missing_frames = [
        f for f in range(first, last + 1) if f not in frames
    ]
    for f in report.missing_frames:
        report.issues.append(Issue(f, "frame missing from sequence"))

    baseline_resolved = None
    baseline_window = None
    baseline_display = None
    for f in report.frames_found:
        path = frames[f]
        try:
            header = parse_header(path)
        except ExrHeaderError as exc:
            report.issues.append(Issue(f, f"unreadable header: {exc}"))
            continue

        resolved = _resolve_aovs(header.channels, spec, f, report)

        if baseline_resolved is None:
            baseline_resolved = resolved
            baseline_window = header.data_window
            baseline_display = header.display_window
            for (aov, label), (chan, ptype) in resolved.items():
                report.resolved.setdefault(aov, {})[label] = (chan, ptype)
            continue

        for key, expect in baseline_resolved.items():
            got = resolved.get(key)
            if got is None:
                continue  # already reported as missing/typed above
            # Channel names may drift across frames (spec alternatives);
            # the pixel type must not.
            if got[1] != expect[1]:
                aov, label = key
                report.issues.append(
                    Issue(
                        f,
                        f"AOV '{aov}' channel '{label}' type conflicts with "
                        f"frame {first}: {got[0]}({got[1]}) vs "
                        f"{expect[0]}({expect[1]})",
                    )
                )

        if header.data_window != baseline_window:
            report.issues.append(
                Issue(
                    f,
                    f"dataWindow {header.data_window} differs from "
                    f"frame {first} {baseline_window}",
                )
            )
        if header.display_window != baseline_display:
            report.issues.append(
                Issue(
                    f,
                    f"displayWindow {header.display_window} differs from "
                    f"frame {first} {baseline_display}",
                )
            )
    return report
