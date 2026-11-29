"""CLI: validate a VFX-returned EXR sequence before conform.

Exit code 0 = sequence satisfies the AOV contract and comp reference.
Exit code 1 = conform BLOCKED (missing AOV, type conflict, bad range).
Exit code 2 = usage / input error.
"""

from __future__ import annotations

import argparse
import sys

from .compref import CompRefError, check_comp_ref, load_comp_ref
from .sequence import validate_sequence
from .spec import SpecError, load_spec


def build_parser() -> argparse.ArgumentParser:
    p = argparse.ArgumentParser(
        prog="exr-conform",
        description="Validate every frame of an EXR sequence against an "
        "AOV contract before conform.",
    )
    p.add_argument("pattern", help="sequence pattern, e.g. shot.####.exr")
    p.add_argument("--spec", required=True, help="AOV contract JSON")
    p.add_argument("--comp", help="composition reference JSON (optional)")
    return p


def main(argv=None) -> int:
    args = build_parser().parse_args(argv)

    try:
        spec = load_spec(args.spec)
    except (SpecError, OSError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2

    report = validate_sequence(args.pattern, spec)

    if args.comp:
        try:
            comp = load_comp_ref(args.comp)
        except (CompRefError, OSError) as exc:
            print(f"error: {exc}", file=sys.stderr)
            return 2
        report.issues.extend(check_comp_ref(comp, report, spec.names))

    rng = report.frame_range
    if rng:
        print(f"frames: {rng[0]}-{rng[1]} ({len(report.frames_found)} files)")
    for aov, slots in sorted(report.resolved.items()):
        for label, (chan, ptype) in sorted(slots.items()):
            print(f"  aov {aov}: {label} -> {chan} ({ptype})")

    if report.ok:
        print("CONFORM OK: all frames satisfy the AOV contract")
        return 0

    print(f"CONFORM BLOCKED: {len(report.issues)} issue(s)", file=sys.stderr)
    for issue in report.issues:
        print(f"  - {issue}", file=sys.stderr)
    return 1


if __name__ == "__main__":
    sys.exit(main())
