"""End-to-end demo: hidden noise table is restored instead of reused."""

from __future__ import annotations

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from snapshot import SnapshotEngine
from snapshot.demo import NoiseGeneratorPlugin


def main() -> None:
    saved_plugin = NoiseGeneratorPlugin(seed=2026)
    saved_plugin.set_parameter("gain", 0.8)
    snapshot = SnapshotEngine([saved_plugin]).capture()

    current_session_plugin = NoiseGeneratorPlugin(seed=1)
    current_session_plugin.set_parameter("gain", 0.2)
    report = SnapshotEngine([current_session_plugin]).restore(snapshot)

    print(f"restore success: {report.success}")
    for result in report.results:
        for check in result.checks:
            print(f"  {check.kind}/{check.name}: {check.status.value}")

    restored_state = current_session_plugin.export_state()
    saved_state = saved_plugin.export_state()
    assert restored_state["noise_table"] == saved_state["noise_table"]
    assert restored_state["seed"] == saved_state["seed"]
    assert current_session_plugin.get_parameter("gain") == 0.8
    print("hidden noise table, seed and gain all match the saved snapshot")


if __name__ == "__main__":
    main()
