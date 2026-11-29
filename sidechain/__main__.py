"""Command-line entry point for the sidechain audit."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

from .engine import build_frame_powers
from .metrics import MetricLimits
from .report import build_report
from .scene import generate_scene


def _parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--out",
        type=Path,
        default=Path("artifacts/sidechain"),
        help="report and curve output directory",
    )
    parser.add_argument("--sample-rate", type=int, default=48_000)
    parser.add_argument("--duration", type=float, default=20.0)
    parser.add_argument("--control-ms", type=float, default=1.0)
    parser.add_argument(
        "--strict",
        action="store_true",
        help="exit non-zero when the production bank has any defect",
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = _parser().parse_args(argv)
    scene = generate_scene(
        sample_rate=args.sample_rate,
        duration_s=args.duration,
    )
    powers = build_frame_powers(scene, control_ms=args.control_ms)
    report = build_report(
        scene,
        powers,
        args.out,
        limits=MetricLimits(),
    )
    selected = report["recommendation"]
    production = report["production_bank"]
    print(json.dumps(selected, indent=2, ensure_ascii=False))
    print(json.dumps(production["metrics"], indent=2, ensure_ascii=False))
    defects = str(production["metrics"]["defects"])
    return 1 if args.strict and defects else 0


if __name__ == "__main__":
    raise SystemExit(main())
