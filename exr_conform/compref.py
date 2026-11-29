"""Composition reference check.

A comp reference (JSON) records what the compositing script expects
from the VFX return: the sequence path, the frame range it consumes
and the AOVs it wires in. The conform is blocked unless the actual
sequence fully satisfies that reference.
"""

from __future__ import annotations

import json
import os

from .sequence import Issue, SequenceReport


class CompRefError(Exception):
    pass


def load_comp_ref(path: str) -> dict:
    with open(path, "r", encoding="utf-8") as fh:
        raw = json.load(fh)
    for key in ("sequence", "frame_range", "required_aovs"):
        if key not in raw:
            raise CompRefError(f"{path}: missing key {key!r}")
    fr = raw["frame_range"]
    if not (isinstance(fr, list) and len(fr) == 2 and fr[0] <= fr[1]):
        raise CompRefError(f"{path}: frame_range must be [first, last]")
    return raw


def check_comp_ref(comp: dict, report: SequenceReport, spec_names) -> list:
    """Return a list of Issue; empty means the reference is satisfied."""
    issues = []

    ref_pattern = comp["sequence"]
    if os.path.normpath(ref_pattern) != os.path.normpath(report.pattern):
        issues.append(
            Issue(
                None,
                f"comp references {ref_pattern!r} but checked "
                f"{report.pattern!r}",
            )
        )

    first, last = comp["frame_range"]
    found = set(report.frames_found)
    missing = [f for f in range(first, last + 1) if f not in found]
    if missing:
        shown = ", ".join(str(f) for f in missing[:10])
        more = "..." if len(missing) > 10 else ""
        issues.append(
            Issue(
                None,
                f"comp needs frames {first}-{last}, missing: {shown}{more}",
            )
        )

    spec_set = set(spec_names)
    for aov in comp["required_aovs"]:
        if aov not in spec_set:
            issues.append(
                Issue(None, f"comp requires AOV '{aov}' not declared in spec")
            )
        elif aov not in report.resolved:
            issues.append(
                Issue(None, f"comp requires AOV '{aov}' but it did not resolve")
            )
    return issues
