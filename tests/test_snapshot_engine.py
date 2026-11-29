from __future__ import annotations

import tempfile
import unittest
from pathlib import Path
from typing import Any

from snapshot import (
    CheckStatus,
    PluginBase,
    Snapshot,
    SnapshotEngine,
)
from snapshot.demo import GainPlugin, NoiseGeneratorPlugin, OpaqueStatePlugin


class MutableVersionPlugin(PluginBase):
    def __init__(self, plugin_id: str, version: str) -> None:
        self.plugin_id = plugin_id
        self.plugin_version = version
        self.level = 0.0
        self.secret = "initial"

    def enumerate_parameters(self) -> list[str]:
        return ["level"]

    def get_parameter(self, name: str) -> Any:
        if name != "level":
            raise KeyError(name)
        return self.level

    def set_parameter(self, name: str, value: Any) -> None:
        if name != "level":
            raise KeyError(name)
        self.level = value

    def export_state(self) -> dict[str, Any]:
        return {"secret": self.secret}

    def import_state(self, state: dict[str, Any]) -> None:
        self.secret = state["secret"]


class SnapshotEngineTest(unittest.TestCase):
    def test_non_enumerable_parameter_cannot_be_restored(self) -> None:
        plugin = MutableVersionPlugin("mut", "1.0.0")
        saved_snapshot = SnapshotEngine([plugin]).capture()
        saved_snapshot.plugins["mut"].parameters["hidden_knob"] = 1

        target = MutableVersionPlugin("mut", "1.0.0")
        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertFalse(report.success)
        check = next(
            check
            for check in report.failed_checks()
            if check.kind == "parameter" and check.name == "hidden_knob"
        )
        self.assertEqual(check.status, CheckStatus.UNKNOWN)

    def test_round_trip_restores_parameters_and_hidden_state(self) -> None:
        original = NoiseGeneratorPlugin(seed=42)
        original.set_parameter("gain", 0.75)
        saved_snapshot = SnapshotEngine([original]).capture()

        restored = NoiseGeneratorPlugin(seed=999)
        restored.set_parameter("gain", 0.1)
        self.assertNotEqual(
            original.export_state()["noise_table"],
            restored.export_state()["noise_table"],
        )

        report = SnapshotEngine([restored]).restore(saved_snapshot)

        self.assertTrue(report.success)
        self.assertEqual(restored.get_parameter("gain"), 0.75)
        self.assertEqual(
            restored.export_state()["noise_table"],
            original.export_state()["noise_table"],
        )
        self.assertEqual(restored.export_state()["seed"], 42)

    def test_hidden_state_is_captured_not_left_to_session(self) -> None:
        original = NoiseGeneratorPlugin(seed=7)
        saved_snapshot = SnapshotEngine([original]).capture()

        self.assertIn("noise_table", saved_snapshot.plugins[original.plugin_id].state)
        self.assertIn("seed", saved_snapshot.plugins[original.plugin_id].state)

        current_session_plugin = NoiseGeneratorPlugin(seed=123456)
        report = SnapshotEngine([current_session_plugin]).restore(saved_snapshot)

        self.assertTrue(report.success)
        self.assertEqual(
            current_session_plugin.export_state()["noise_table"],
            original.export_state()["noise_table"],
        )

    def test_unknown_state_entry_cannot_be_marked_successful(self) -> None:
        plugin = MutableVersionPlugin("mut", "1.0.0")
        saved_snapshot = SnapshotEngine([plugin]).capture()
        saved_snapshot.plugins["mut"].state["mystery"] = 123

        target = MutableVersionPlugin("mut", "1.0.0")
        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertFalse(report.success)
        check = next(
            check
            for check in report.failed_checks()
            if check.kind == "state" and check.name == "mystery"
        )
        self.assertEqual(check.status, CheckStatus.UNKNOWN)

    def test_plugin_returning_unknown_fails_overall_restore(self) -> None:
        plugin = OpaqueStatePlugin()
        saved_snapshot = SnapshotEngine([plugin]).capture()
        target = OpaqueStatePlugin()

        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertFalse(report.success)
        self.assertEqual(report.results[0].status, CheckStatus.UNKNOWN)

    def test_version_mismatch_fails_closed_without_applying_state(self) -> None:
        plugin = MutableVersionPlugin("mut", "1.0.0")
        plugin.secret = "saved-secret"
        saved_snapshot = SnapshotEngine([plugin]).capture()

        target = MutableVersionPlugin("mut", "2.0.0")
        target.secret = "session-secret"
        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertFalse(report.success)
        self.assertEqual(target.secret, "session-secret")
        version_check = report.results[0].checks[0]
        self.assertEqual(version_check.status, CheckStatus.VERSION_MISMATCH)

    def test_version_mismatch_can_be_explicitly_allowed(self) -> None:
        plugin = MutableVersionPlugin("mut", "1.0.0")
        saved_snapshot = SnapshotEngine([plugin]).capture()

        target = MutableVersionPlugin("mut", "2.0.0")
        target.is_compatible_version = lambda saved_version: True
        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertTrue(report.success)

    def test_missing_plugin_is_reported_not_successful(self) -> None:
        plugin = GainPlugin()
        saved_snapshot = SnapshotEngine([plugin]).capture()

        report = SnapshotEngine([]).restore(saved_snapshot)

        self.assertFalse(report.success)
        self.assertEqual(report.results[0].status, CheckStatus.MISSING)

    def test_each_parameter_is_checked_individually(self) -> None:
        original = GainPlugin()
        saved_snapshot = SnapshotEngine([original]).capture()

        class ClampingGain(GainPlugin):
            def set_parameter(self, name: str, value: Any) -> None:
                if name == "level_db":
                    value = max(-12.0, value)
                super().set_parameter(name, value)

        target = ClampingGain()
        target.set_parameter("level_db", -12.0)
        saved_snapshot.plugins["gain"].parameters["level_db"] = -99.0
        report = SnapshotEngine([target]).restore(saved_snapshot)

        self.assertFalse(report.success)
        parameter_checks = [
            check
            for check in report.results[0].checks
            if check.kind == "parameter"
        ]
        self.assertEqual(
            {check.name: check.status for check in parameter_checks},
            {
                "level_db": CheckStatus.MISMATCH,
                "bypass": CheckStatus.OK,
            },
        )

    def test_snapshot_persists_to_json(self) -> None:
        engine = SnapshotEngine([NoiseGeneratorPlugin(seed=3), GainPlugin()])
        saved_snapshot = engine.capture()

        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "snapshot.json"
            saved_snapshot.save(path)
            loaded = Snapshot.load(path)

        self.assertEqual(loaded.to_dict(), saved_snapshot.to_dict())
        target = NoiseGeneratorPlugin(seed=3)
        report = SnapshotEngine([target, GainPlugin()]).restore(loaded)
        self.assertTrue(report.success)

    def test_float_round_trip_uses_tolerance(self) -> None:
        original = MutableVersionPlugin("mut", "1.0.0")
        original.level = 0.1 + 0.2
        saved_snapshot = SnapshotEngine([original]).capture()

        target = MutableVersionPlugin("mut", "1.0.0")
        target.level = (0.1 + 0.2) + 1e-15
        report = SnapshotEngine([target]).restore(saved_snapshot)

        parameter_check = next(
            check
            for check in report.results[0].checks
            if check.name == "level"
        )
        self.assertEqual(parameter_check.status, CheckStatus.OK)

    def test_corrupt_snapshot_is_rejected(self) -> None:
        with self.assertRaises(ValueError):
            Snapshot.from_dict(
                {"format_version": 999, "plugins": {}}
            )

    def test_capture_includes_plugin_version(self) -> None:
        plugin = NoiseGeneratorPlugin(seed=1)
        saved_snapshot = SnapshotEngine([plugin]).capture()

        self.assertEqual(
            saved_snapshot.plugins[plugin.plugin_id].version,
            plugin.plugin_version,
        )


if __name__ == "__main__":
    unittest.main()
