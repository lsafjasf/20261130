from __future__ import annotations

import argparse
import csv
from pathlib import Path

from .core import (
    DEFAULT_HARD_EDGE_ATTENUATION_DB,
    EQUAL_POWER_CENTER_ATTENUATION_DB,
    LAW_NAMES,
    SmoothPanLaw,
    trajectory,
)


TRAJECTORY_COLUMNS = (
    "law",
    "pan",
    "left",
    "right",
    "amplitude_sum",
    "power_sum",
    "amplitude_sum_db",
    "power_sum_db",
)


def write_csv(path: Path, columns: tuple[str, ...], rows: list[dict]) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=columns)
        writer.writeheader()
        writer.writerows(rows)


def build_transition_rows(
    from_law: str,
    to_law: str,
    sample_rate: float,
    transition_seconds: float,
    pan: float,
    center_db: float,
    edge_db: float,
) -> list[dict[str, float | str]]:
    frame_count = max(1, round(sample_rate * transition_seconds))
    panner = SmoothPanLaw(
        from_law,  # type: ignore[arg-type]
        sample_rate=sample_rate,
        transition_seconds=transition_seconds,
        log_center_attenuation_db=center_db,
        log_hard_edge_attenuation_db=edge_db,
    )
    rows: list[dict[str, float | str]] = []
    initial = panner.process(pan)
    rows.append(
        {
            "frame": 0,
            "time_seconds": 0.0,
            "pan": pan,
            "from_law": from_law,
            "to_law": to_law,
            "left": initial.left,
            "right": initial.right,
            "amplitude_sum": initial.amplitude_sum,
            "power_sum": initial.power_sum,
            "power_sum_db": initial.power_sum_db,
        }
    )
    for frame in range(1, frame_count + 1):
        gains = panner.process(pan, to_law)  # type: ignore[arg-type]
        rows.append(
            {
                "frame": frame,
                "time_seconds": frame / sample_rate,
                "pan": pan,
                "from_law": from_law,
                "to_law": to_law,
                "left": gains.left,
                "right": gains.right,
                "amplitude_sum": gains.amplitude_sum,
                "power_sum": gains.power_sum,
                "power_sum_db": gains.power_sum_db,
            }
        )
    return rows


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        description="Compare stereo pan laws and export gain trajectories."
    )
    parser.add_argument(
        "--trajectory-out",
        type=Path,
        default=Path("artifacts/pan_law_trajectory.csv"),
    )
    parser.add_argument(
        "--transition-out",
        type=Path,
        default=Path("artifacts/law_transition.csv"),
    )
    parser.add_argument("--steps", type=int, default=21)
    parser.add_argument("--sample-rate", type=float, default=48000.0)
    parser.add_argument("--transition-seconds", type=float, default=0.02)
    parser.add_argument("--pan", type=float, default=0.0)
    parser.add_argument(
        "--from-law",
        choices=LAW_NAMES,
        default="constant_power",
    )
    parser.add_argument(
        "--to-law",
        choices=LAW_NAMES,
        default="linear",
    )
    parser.add_argument(
        "--log-center-db",
        type=float,
        default=EQUAL_POWER_CENTER_ATTENUATION_DB,
        help="Log-law channel attenuation at center, in dB. Default is exact -3.0103 dB.",
    )
    parser.add_argument(
        "--log-edge-db",
        type=float,
        default=DEFAULT_HARD_EDGE_ATTENUATION_DB,
        help="Log-law attenuation at the opposite hard edge, before exact zero.",
    )
    return parser


def main() -> None:
    args = build_parser().parse_args()
    rows = []
    for law in LAW_NAMES:
        rows.extend(
            trajectory(
                law,
                args.steps,
                args.log_center_db,
                args.log_edge_db,
            )
        )
    write_csv(args.trajectory_out, TRAJECTORY_COLUMNS, rows)

    transition_rows = build_transition_rows(
        args.from_law,
        args.to_law,
        args.sample_rate,
        args.transition_seconds,
        args.pan,
        args.log_center_db,
        args.log_edge_db,
    )
    write_csv(
        args.transition_out,
        (
            "frame",
            "time_seconds",
            "pan",
            "from_law",
            "to_law",
            "left",
            "right",
            "amplitude_sum",
            "power_sum",
            "power_sum_db",
        ),
        transition_rows,
    )
    print(f"wrote {args.trajectory_out} ({len(rows)} rows)")
    print(f"wrote {args.transition_out} ({len(transition_rows)} rows)")


if __name__ == "__main__":
    main()
