"""Report generation and durable control-curve export."""

from __future__ import annotations

import csv
import gzip
import hashlib
import json
from dataclasses import asdict
from pathlib import Path
from typing import Iterable

from .engine import (
    BankResult,
    ControlCurve,
    FramePowers,
    key_with_settings,
    process_bank,
    process_key,
    production_bank,
)
from .metrics import MetricLimits, evaluate_control
from .models import BankConfig, KeyConfig
from .scene import Scene, bus_definitions, source_dbfs


SCAN_THRESHOLDS = (-18.0, -24.0, -30.0)
SCAN_RELEASES = (120.0, 350.0, 900.0)
CSV_COLUMNS = (
    "time_ms",
    "key_level_dbfs",
    "target_gr_db",
    "smoothed_gr_db",
    "applied_gain",
    "hold_active",
)


def _preset(threshold: float, release: float) -> str:
    return f"th{threshold:g}_rel{release:g}"


def _serialize_key(key: KeyConfig) -> dict[str, object]:
    return {
        "id": key.id,
        "sources": [asdict(ref) for ref in key.sources],
        "threshold_dbfs": key.threshold_dbfs,
        "ratio": key.ratio,
        "attack_ms": key.attack_ms,
        "hold_ms": key.hold_ms,
        "release_ms": key.release_ms,
        "range_db": key.range_db,
    }


def _serialize_bank(bank: BankConfig) -> dict[str, object]:
    return {"id": bank.id, "keys": [_serialize_key(key) for key in bank.keys]}


def _write_curve_text(path: Path, curve: ControlCurve) -> int:
    with path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(CSV_COLUMNS)
        for index in range(len(curve)):
            writer.writerow(
                (
                    f"{curve.times_ms[index]:.3f}",
                    f"{curve.key_level_dbfs[index]:.6f}",
                    f"{curve.target_gr_db[index]:.6f}",
                    f"{curve.smoothed_gr_db[index]:.6f}",
                    f"{curve.applied_gain[index]:.9f}",
                    int(curve.hold_active[index]),
                )
            )
    return len(curve)


def _write_curve_gzip(path: Path, curve: ControlCurve) -> int:
    with gzip.open(path, "wt", newline="", encoding="utf-8", compresslevel=6) as handle:
        writer = csv.writer(handle)
        writer.writerow(CSV_COLUMNS)
        for index in range(len(curve)):
            writer.writerow(
                (
                    f"{curve.times_ms[index]:.3f}",
                    f"{curve.key_level_dbfs[index]:.6f}",
                    f"{curve.target_gr_db[index]:.6f}",
                    f"{curve.smoothed_gr_db[index]:.6f}",
                    f"{curve.applied_gain[index]:.9f}",
                    int(curve.hold_active[index]),
                )
            )
    return len(curve)


def _write_combined_gzip(path: Path, result: BankResult) -> int:
    with gzip.open(path, "wt", newline="", encoding="utf-8", compresslevel=6) as handle:
        writer = csv.writer(handle)
        writer.writerow(
            (
                "time_ms",
                "combined_target_gr_db",
                "combined_gr_db",
                "combined_gain",
            )
        )
        for index in range(len(result)):
            writer.writerow(
                (
                    f"{result.times_ms[index]:.3f}",
                    f"{result.combined_target_gr_db[index]:.6f}",
                    f"{result.combined_gr_db[index]:.6f}",
                    f"{result.combined_gain[index]:.9f}",
                )
            )
    return len(result)


def _write_combined_text(path: Path, result: BankResult) -> int:
    with path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.writer(handle)
        writer.writerow(
            (
                "time_ms",
                "combined_target_gr_db",
                "combined_gr_db",
                "combined_gain",
            )
        )
        for index in range(len(result)):
            writer.writerow(
                (
                    f"{result.times_ms[index]:.3f}",
                    f"{result.combined_target_gr_db[index]:.6f}",
                    f"{result.combined_gr_db[index]:.6f}",
                    f"{result.combined_gain[index]:.9f}",
                )
            )
    return len(result)


def _manifest_entry(root: Path, path: Path, rows: int, role: str) -> dict[str, object]:
    digest = hashlib.sha256(path.read_bytes()).hexdigest()
    return {
        "path": path.relative_to(root).as_posix(),
        "role": role,
        "rows": rows,
        "sha256": digest,
    }


def _defect_list(row: dict[str, object]) -> list[str]:
    text = str(row.get("defects", ""))
    return [item for item in text.split(";") if item]


def _selection_score(row: dict[str, object]) -> tuple[float, float, float]:
    bus = str(row["bus"])
    preference = 0.0 if bus == "final_output" else 1.0 if bus == "dialog_plus_insert" else 3.0
    defects = len(_defect_list(row))
    pumping = float(row["pumping_score"] or 0.0)
    tail = float(row["insert_tail_coverage"] or 0.0)
    mean_duck = float(row["mean_gr_speech_db"] or 0.0)
    score = (
        defects * 100.0
        + preference * 10.0
        + pumping * 10.0
        + (1.0 - tail) * 5.0
        + mean_duck / 20.0
    )
    return score, defects, preference


def run_grid(
    scene: Scene,
    powers: FramePowers,
    *,
    output_dir: Path,
    limits: MetricLimits = MetricLimits(),
) -> tuple[list[dict[str, object]], dict[str, object], list[dict[str, object]]]:
    curves_dir = output_dir / "curves" / "scan"
    curves_dir.mkdir(parents=True, exist_ok=True)
    for stale in curves_dir.glob("*.csv.gz"):
        stale.unlink()
    manifest: list[dict[str, object]] = []
    verdicts: list[dict[str, object]] = []

    for base_key in bus_definitions().values():
        for threshold in SCAN_THRESHOLDS:
            for release in SCAN_RELEASES:
                key = key_with_settings(
                    base_key,
                    threshold_dbfs=threshold,
                    release_ms=release,
                )
                curve = process_key(powers, key)
                row = evaluate_control(
                    scene,
                    bus=key.id,
                    preset=key.preset,
                    times_ms=curve.times_ms,
                    target_gr_db=curve.target_gr_db,
                    smoothed_gr_db=curve.smoothed_gr_db,
                    limits=limits,
                )
                verdicts.append(row)
                filename = f"{key.id}__{key.preset}.csv.gz"
                path = curves_dir / filename
                rows = _write_curve_gzip(path, curve)
                manifest.append(
                    _manifest_entry(
                        output_dir,
                        path,
                        rows,
                        f"scan:{key.id}:{key.preset}",
                    )
                )

    selected = min(verdicts, key=_selection_score)
    return verdicts, selected, manifest


def write_verdict_csv(path: Path, rows: Iterable[dict[str, object]]) -> None:
    fields = (
        "bus",
        "preset",
        "speech_coverage",
        "mean_gr_speech_db",
        "max_gr_db",
        "deep_duck_ratio",
        "insert_latency_ms",
        "insert_tail_coverage",
        "pumping_score",
        "pumping_rate_hz",
        "defects",
    )
    with path.open("w", newline="", encoding="utf-8") as handle:
        writer = csv.DictWriter(handle, fieldnames=fields)
        writer.writeheader()
        for row in rows:
            writer.writerow(row)


def _selected_key(row: dict[str, object]) -> KeyConfig:
    key_id = str(row["bus"])
    preset = str(row["preset"])
    threshold = float(preset.split("_")[0].removeprefix("th"))
    release = float(preset.split("_")[1].removeprefix("rel"))
    return key_with_settings(
        bus_definitions()[key_id],
        threshold_dbfs=threshold,
        release_ms=release,
    )


def build_report(
    scene: Scene,
    powers: FramePowers,
    output_dir: Path,
    *,
    limits: MetricLimits = MetricLimits(),
) -> dict[str, object]:
    output_dir.mkdir(parents=True, exist_ok=True)
    verdicts, selected, manifest = run_grid(
        scene,
        powers,
        output_dir=output_dir,
        limits=limits,
    )
    write_verdict_csv(output_dir / "scan_verdict.csv", verdicts)

    selected_dir = output_dir / "curves" / "selected"
    selected_dir.mkdir(parents=True, exist_ok=True)

    single_key = _selected_key(selected)
    single_curve = process_key(powers, single_key)
    single_path = selected_dir / "recommended_single_key.csv"
    single_rows = _write_curve_text(single_path, single_curve)
    manifest.append(
        _manifest_entry(
            output_dir,
            single_path,
            single_rows,
            f"selected-single-key:{single_key.id}:{single_key.preset}",
        )
    )

    bank = production_bank()
    bank_result = process_bank(powers, bank)
    bank_metrics = evaluate_control(
        scene,
        bus=bank.id,
        preset="multi_key",
        times_ms=bank_result.times_ms,
        target_gr_db=bank_result.combined_target_gr_db,
        smoothed_gr_db=bank_result.combined_gr_db,
        limits=limits,
    )
    for key_id, curve in bank_result.curves.items():
        path = selected_dir / f"{key_id}.csv"
        rows = _write_curve_text(path, curve)
        manifest.append(
            _manifest_entry(
                output_dir,
                path,
                rows,
                f"production-key:{key_id}",
            )
        )
    combined_path = selected_dir / "combined.csv"
    combined_rows = _write_combined_text(combined_path, bank_result)
    manifest.append(
        _manifest_entry(
            output_dir,
            combined_path,
            combined_rows,
            "production-combined",
        )
    )

    manifest_path = output_dir / "curve_manifest.json"
    manifest_doc = {
        "schema_version": 1,
        "curve_count": len(manifest),
        "rows_per_curve": powers.frame_count,
        "columns": list(CSV_COLUMNS),
        "files": manifest,
    }
    manifest_path.write_text(
        json.dumps(manifest_doc, indent=2, ensure_ascii=False) + "\n",
        encoding="utf-8",
    )

    report: dict[str, object] = {
        "schema_version": 1,
        "scene": {
            "sample_rate": scene.sample_rate,
            "duration_s": round(scene.duration, 6),
            "control_ms": powers.control_ms,
            "control_frames": powers.frame_count,
            "dialogue_spans": [
                {"start_s": span.start_s, "end_s": span.end_s}
                for span in scene.scenario.dialogue_spans
            ],
            "insert_spans": [
                {"start_s": span.start_s, "end_s": span.end_s}
                for span in scene.scenario.insert_spans
            ],
            "source_levels_dbfs": {
                source_id: round(source_dbfs(scene, source_id), 2)
                for source_id in scene.sources
            },
        },
        "limits": asdict(limits),
        "scan": {
            "key_buses": [_serialize_key(key) for key in bus_definitions().values()],
            "thresholds_dbfs": list(SCAN_THRESHOLDS),
            "release_times_ms": list(SCAN_RELEASES),
            "results": verdicts,
        },
        "recommendation": {
            "single_key": _serialize_key(single_key),
            "metrics": selected,
            "rationale": (
                "Final/program voice keys include inserted material, while a "
                "dedicated insert key gives a fast attack. Music is never a key "
                "source, removing the self-ducking feedback path."
            ),
        },
        "production_bank": {
            "config": _serialize_bank(bank),
            "metrics": bank_metrics,
            "curve_manifest": [
                entry for entry in manifest if str(entry["role"]).startswith("production-")
            ],
        },
    }
    report_path = output_dir / "report.json"
    report_path.write_text(
        json.dumps(report, indent=2, ensure_ascii=False) + "\n",
        encoding="utf-8",
    )
    return report
