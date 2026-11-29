"""Command-line entry point for the conform engine."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path
from typing import Any, Sequence

from .conform import RenderProfile, conform_timeline
from .errors import ConformError
from .model import parse_timeline

EXIT_OK = 0
EXIT_USAGE = 1
EXIT_OVERFLOW = 2
EXIT_REFUSED = 3


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="timeline-conform",
        description=(
            "Conform animated safe areas, text bounds, and transforms "
            "without flattening away their metadata."
        ),
    )
    parser.add_argument("input", help="timeline JSON file, or - for stdin")
    parser.add_argument("-o", "--output", help="output report path, or - for stdout")
    parser.add_argument(
        "--profile",
        choices=[profile.value for profile in RenderProfile],
        default=RenderProfile.LAYERED.value,
        help="target renderer capability (default: layered)",
    )
    parser.add_argument("--width", type=int, help="output width in pixels")
    parser.add_argument("--height", type=int, help="output height in pixels")
    parser.add_argument("--fps", type=float, help="output frame rate")
    parser.add_argument(
        "--no-frame-plans",
        action="store_true",
        help="omit the per-frame plan array from the report",
    )
    parser.add_argument(
        "--allow-overflow",
        action="store_true",
        help="write the report but exit 0 when text crosses a boundary",
    )
    parser.add_argument(
        "--compact",
        action="store_true",
        help="emit compact JSON instead of indented JSON",
    )
    return parser


def _read_json(path: str) -> Any:
    if path == "-":
        return json.load(sys.stdin)
    return json.loads(Path(path).read_text(encoding="utf-8"))


def _write_json(document: dict[str, Any], path: str | None, compact: bool) -> None:
    text = json.dumps(
        document,
        ensure_ascii=False,
        indent=None if compact else 2,
        separators=(",", ":") if compact else None,
    )
    if path in (None, "-"):
        sys.stdout.write(text)
        sys.stdout.write("\n")
        return
    Path(path).write_text(text + "\n", encoding="utf-8")


def _error(message: str, issues: list[dict[str, Any]] | None = None) -> None:
    payload = {"error": message}
    if issues:
        payload["issues"] = issues
    sys.stderr.write(json.dumps(payload, ensure_ascii=False) + "\n")


def main(argv: Sequence[str] | None = None) -> int:
    parser = _parser()
    args = parser.parse_args(argv)
    try:
        source = _read_json(args.input)
        timeline = parse_timeline(source)
        result = conform_timeline(
            timeline,
            profile=args.profile,
            width=args.width,
            height=args.height,
            fps=args.fps,
            include_frames=not args.no_frame_plans,
        )
    except json.JSONDecodeError as error:
        _error(f"invalid JSON: {error.msg} at line {error.lineno}, column {error.colno}")
        return EXIT_USAGE
    except OSError as error:
        _error(f"cannot read or write file: {error}")
        return EXIT_USAGE
    except ConformError as error:
        sys.stderr.write(
            json.dumps(error.to_dict(), ensure_ascii=False, indent=2) + "\n"
        )
        return EXIT_REFUSED

    try:
        _write_json(result.to_dict(), args.output, args.compact)
    except OSError as error:
        _error(f"cannot write report: {error}")
        return EXIT_USAGE

    if not result.ok and not args.allow_overflow:
        summary = result.document["validation"]["summary"]
        _error(
            "text crossed its allowed boundary",
            [
                {
                    "code": "overflow_detected",
                    "issues": summary["issue_count"],
                    "safe_area_overflow_frames": summary[
                        "safe_area_overflow_frames"
                    ],
                    "frame_overflow_frames": summary["frame_overflow_frames"],
                }
            ],
        )
        return EXIT_OVERFLOW
    return EXIT_OK


if __name__ == "__main__":
    raise SystemExit(main())
