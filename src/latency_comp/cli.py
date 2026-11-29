"""Command-line entry point for reconstruction and map inspection."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from .errors import LatencyCompensationError
from .scenario import (
    compensation_map_to_dict,
    load_scenario,
    render_compensation_text,
)


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="latency-comp",
        description="Reconstruct a bus-aligned latency compensation map from JSON evidence.",
    )
    parser.add_argument("scenario", help="scenario JSON file, or - for stdin")
    parser.add_argument(
        "-f",
        "--format",
        choices=("json", "text"),
        default="json",
        help="output format (default: json)",
    )
    parser.add_argument("-o", "--output", help="write output to a file instead of stdout")
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    try:
        if args.scenario == "-":
            payload = json.load(sys.stdin)
            from .scenario import compensation_map_from_scenario

            compensation_map = compensation_map_from_scenario(payload)
        else:
            compensation_map = load_scenario(args.scenario)

        if args.format == "json":
            rendered = json.dumps(
                compensation_map_to_dict(compensation_map),
                indent=2,
                sort_keys=False,
            ) + "\n"
        else:
            rendered = render_compensation_text(compensation_map) + "\n"

        if args.output:
            Path(args.output).write_text(rendered, encoding="utf-8")
        else:
            sys.stdout.write(rendered)
    except (LatencyCompensationError, OSError, ValueError, json.JSONDecodeError) as exc:
        sys.stderr.write(f"latency-comp: {exc}\n")
        return 2
    return 0

