from __future__ import annotations

import json
import tempfile
import unittest
from pathlib import Path

from sidechain.engine import (
    build_frame_powers,
    key_with_settings,
    process_bank,
    process_key,
    production_bank,
)
from sidechain.metrics import evaluate_control
from sidechain.models import Scenario, Span
from sidechain.report import build_report
from sidechain.scene import bus_definitions, generate_scene, source_dbfs


SHORT_SCENARIO = Scenario(
    dialogue_spans=(Span(0.3, 1.8), Span(3.2, 4.8)),
    insert_spans=(Span(2.1, 3.0),),
    fx_spans=(Span(0.0, 0.25), Span(4.9, 5.4)),
)


def short_scene():
    return generate_scene(
        sample_rate=8_000,
        duration_s=6.0,
        scenario=SHORT_SCENARIO,
    )


def metrics_for(scene, key, control_ms=2.0):
    powers = build_frame_powers(scene, control_ms=control_ms)
    curve = process_key(powers, key)
    return (
        powers,
        curve,
        evaluate_control(
            scene,
            bus=key.id,
            preset=key.preset,
            times_ms=curve.times_ms,
            target_gr_db=curve.target_gr_db,
            smoothed_gr_db=curve.smoothed_gr_db,
        ),
    )


class SceneTests(unittest.TestCase):
    def test_scene_contains_insert_and_music_evidence(self):
        scene = short_scene()
        self.assertEqual(scene.frame_count, 48_000)
        self.assertEqual(scene.scenario.insert_spans[0].start_s, 2.1)
        self.assertLess(source_dbfs(scene, "music"), -20.0)
        self.assertGreater(source_dbfs(scene, "insert"), -18.0)

    def test_overlapping_spans_are_rejected(self):
        with self.assertRaises(ValueError):
            Scenario(
                dialogue_spans=(Span(1.0, 2.0), Span(1.5, 2.5)),
                insert_spans=(Span(3.0, 4.0),),
                fx_spans=(Span(5.0, 6.0),),
            )


class DuckingTests(unittest.TestCase):
    def test_insert_key_fixes_final_output_miss(self):
        scene = short_scene()
        _, _, premix = metrics_for(
            scene,
            key_with_settings(
                bus_definitions()["dialog_premix"],
                threshold_dbfs=-24.0,
                release_ms=350.0,
            ),
        )
        _, _, final = metrics_for(
            scene,
            key_with_settings(
                bus_definitions()["final_output"],
                threshold_dbfs=-24.0,
                release_ms=350.0,
            ),
        )
        self.assertIn("insert_not_ducked", premix["defects"])
        self.assertNotIn("insert_not_ducked", final["defects"])
        self.assertGreaterEqual(final["insert_tail_coverage"], 0.90)
        self.assertLessEqual(final["insert_latency_ms"], 120.0)

    def test_release_time_changes_recovery_tail(self):
        scene = short_scene()
        powers = build_frame_powers(scene, control_ms=2.0)
        base = bus_definitions()["dialog_premix"]
        fast = process_key(
            powers,
            key_with_settings(base, threshold_dbfs=-24.0, release_ms=120.0),
        )
        slow = process_key(
            powers,
            key_with_settings(base, threshold_dbfs=-24.0, release_ms=900.0),
        )
        frame = next(
            index
            for index, time_ms in enumerate(powers.times_ms)
            if time_ms >= 2_100.0
        )
        self.assertGreater(slow.smoothed_gr_db[frame], fast.smoothed_gr_db[frame] + 1.0)

    def test_bank_keeps_every_key_curve_and_max_combines(self):
        scene = short_scene()
        powers = build_frame_powers(scene, control_ms=2.0)
        bank = production_bank()
        result = process_bank(powers, bank)
        self.assertEqual(set(result.curves), {"dialogue", "insert", "program_fallback"})
        self.assertEqual(len(result), powers.frame_count)
        for index in range(0, len(result), 31):
            expected = max(
                curve.smoothed_gr_db[index] for curve in result.curves.values()
            )
            self.assertAlmostEqual(result.combined_gr_db[index], expected, places=9)
            self.assertAlmostEqual(
                result.combined_gain[index],
                10.0 ** (-expected / 20.0),
                places=9,
            )


class MetricTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.scene = generate_scene()
        cls.powers = build_frame_powers(cls.scene, control_ms=1.0)

    def test_detects_speech_crush_and_music_pumping(self):
        key = key_with_settings(
            bus_definitions()["final_output"],
            threshold_dbfs=-30.0,
            release_ms=120.0,
        )
        curve = process_key(self.powers, key)
        metrics = evaluate_control(
            self.scene,
            bus=key.id,
            preset=key.preset,
            times_ms=curve.times_ms,
            target_gr_db=curve.target_gr_db,
            smoothed_gr_db=curve.smoothed_gr_db,
        )
        self.assertIn("speech_crushed_over_duck", metrics["defects"])
        self.assertIn("music_pumping", metrics["defects"])
        self.assertGreaterEqual(metrics["pumping_score"], 0.45)
        self.assertGreaterEqual(metrics["pumping_rate_hz"], 3.5)
        self.assertLessEqual(metrics["pumping_rate_hz"], 5.0)

    def test_conservative_final_key_is_clean(self):
        key = key_with_settings(
            bus_definitions()["final_output"],
            threshold_dbfs=-18.0,
            release_ms=120.0,
        )
        curve = process_key(self.powers, key)
        metrics = evaluate_control(
            self.scene,
            bus=key.id,
            preset=key.preset,
            times_ms=curve.times_ms,
            target_gr_db=curve.target_gr_db,
            smoothed_gr_db=curve.smoothed_gr_db,
        )
        self.assertEqual(metrics["defects"], "")
        self.assertLessEqual(metrics["insert_latency_ms"], 20.0)
        self.assertGreater(metrics["insert_tail_coverage"], 0.99)


class ReportTests(unittest.TestCase):
    def test_every_control_curve_is_preserved(self):
        scene = short_scene()
        powers = build_frame_powers(scene, control_ms=2.0)
        with tempfile.TemporaryDirectory() as temp:
            root = Path(temp)
            report = build_report(scene, powers, root)
            manifest = json.loads((root / "curve_manifest.json").read_text())
            self.assertEqual(manifest["curve_count"], 41)
            self.assertEqual(len(manifest["files"]), 41)
            self.assertEqual(len(report["scan"]["results"]), 36)
            for entry in manifest["files"]:
                path = root / entry["path"]
                self.assertTrue(path.is_file(), entry["path"])
                self.assertEqual(entry["rows"], powers.frame_count)
                self.assertEqual(len(entry["sha256"]), 64)
            production = {
                entry["role"]
                for entry in manifest["files"]
                if entry["role"].startswith("production-")
            }
            self.assertIn("production-combined", production)
            self.assertIn("production-key:dialogue", production)
            self.assertIn("production-key:insert", production)
            self.assertIn("production-key:program_fallback", production)


if __name__ == "__main__":
    unittest.main()
