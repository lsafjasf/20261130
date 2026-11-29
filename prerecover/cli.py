from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from . import __version__
from .service import recover


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="prerecover",
        description=(
            "Recover a complete pre-event clip from a circular camera buffer. "
            "A failed decode blocks the export instead of inserting black frames."
        ),
    )
    parser.add_argument("source", type=Path, help="buffered source media file")
    parser.add_argument(
        "-o",
        "--output-dir",
        type=Path,
        default=Path("prerecover-output"),
        help="directory for the clip and recovery reports",
    )
    parser.add_argument(
        "--trigger",
        default="end",
        help="trigger in seconds relative to source start, or 'end' (default)",
    )
    parser.add_argument(
        "--pre-roll",
        type=float,
        default=None,
        help="requested seconds of footage before the trigger",
    )
    parser.add_argument(
        "--output-name",
        default="pre-event.mp4",
        help="exported clip filename (default: pre-event.mp4)",
    )
    parser.add_argument(
        "--dry-run",
        action="store_true",
        help="analyze and validate without writing the clip",
    )
    parser.add_argument(
        "--force",
        action="store_true",
        help="replace an existing exported clip",
    )
    parser.add_argument(
        "--json",
        action="store_true",
        dest="print_json",
        help="print the full machine-readable report to stdout",
    )
    parser.add_argument("--version", action="version", version=__version__)
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_parser().parse_args(argv)
    name = Path(args.output_name)
    if name.name != args.output_name or name.suffix.lower() not in {".mp4", ".mov", ".mkv"}:
        print(
            "--output-name must be a filename with .mp4, .mov, or .mkv suffix",
            file=sys.stderr,
        )
        return 2

    try:
        report = recover(
            args.source,
            args.output_dir,
            trigger=args.trigger,
            pre_roll=args.pre_roll,
            dry_run=args.dry_run,
            output_name=args.output_name,
            force=args.force,
        )
    except KeyboardInterrupt:
        print("interrupted", file=sys.stderr)
        return 130
    except Exception as exc:
        print(f"fatal: {exc}", file=sys.stderr)
        return 2

    if args.print_json:
        print(json.dumps(report, ensure_ascii=False, indent=2))
    else:
        source = report.get("source") or {}
        selected = report.get("selected_range") or {}
        gap = report.get("buffer_gap") or {}
        print(
            f"status={report['status']} "
            f"start={selected.get('complete_start_offset_seconds', 'n/a')} "
            f"gap={gap.get('gap_seconds', 'n/a')}"
        )
        print(f"source={source.get('path', args.source)}")
        output = report.get("output") or {}
        if output.get("path"):
            print(f"clip={output['path']}")
        if report.get("error"):
            print(f"error={report['error'].get('message')}", file=sys.stderr)
        print(f"report={args.output_dir / 'recovery-report.md'}")

    return 0 if report["status"] in {"exported", "ready"} else 3
