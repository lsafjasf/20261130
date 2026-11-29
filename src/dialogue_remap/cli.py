"""Command-line interface for dialogue premix migration."""

from __future__ import annotations

import argparse
from pathlib import Path
import sys

from . import __version__
from .edl import EdlParseError
from .mapper import build_plan
from .segments import SegmentParseError
from .writer import write_outputs


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="dialogue-remap",
        description=(
            "Reconform a dialogue premix to a recut EDL with frame-accurate, "
            "non-stretching source/record mapping."
        ),
    )
    parser.add_argument("--edl", required=True, help="new picture EDL (CMX 3600)")
    parser.add_argument(
        "--segments",
        required=True,
        help="old audio segments (CSV, JSON, or JSONL)",
    )
    parser.add_argument("--fps", type=int, default=25, help="timecode rate (default: 25)")
    df_group = parser.add_mutually_exclusive_group()
    df_group.add_argument(
        "--drop-frame",
        dest="drop_frame",
        action="store_true",
        default=None,
        help="force drop-frame timecode",
    )
    df_group.add_argument(
        "--non-drop-frame",
        dest="drop_frame",
        action="store_false",
        help="force non-drop timecode",
    )
    parser.add_argument(
        "--track",
        action="append",
        help="picture track to read; repeat or comma-separate (default: V)",
    )
    parser.add_argument(
        "--out",
        default="migration-out",
        help="output directory (default: migration-out)",
    )
    parser.add_argument(
        "--title",
        default="Dialogue Premix Migration",
        help="report title",
    )
    parser.add_argument(
        "--strict",
        action="store_true",
        help="exit 1 when any dropped event, remix, rerecord, or review marker exists",
    )
    parser.add_argument("--version", action="version", version=__version__)
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = _parser()
    args = parser.parse_args(argv)
    tracks: list[str] | None = None
    if args.track:
        tracks = [
            item.strip()
            for value in args.track
            for item in value.split(",")
            if item.strip()
        ]
    try:
        plan = build_plan(
            args.edl,
            args.segments,
            fps=args.fps,
            drop_frame=args.drop_frame,
            tracks=tracks,
        )
        paths = write_outputs(plan, Path(args.out), title=args.title)
    except (EdlParseError, SegmentParseError, OSError, ValueError) as exc:
        print(f"dialogue-remap: error: {exc}", file=sys.stderr)
        return 2

    counts = plan.counts()
    print(
        f"Migrated {counts['migrated_segments']} segment(s); "
        f"{counts['dropped_events']} dropped; "
        f"{counts['rerecord']} re-record and {counts['remix']} remix marker(s)."
    )
    print(f"Report: {paths['migration_report.md']}")
    print(f"Plan:   {paths['migration_plan.json']}")
    print(f"EDL:    {paths['migrated_dialogue.edl']}")
    if args.strict and (plan.dropped or plan.issues):
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
