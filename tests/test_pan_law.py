import math
import tempfile
import unittest
from pathlib import Path

from pan_law.cli import build_transition_rows, write_csv
from pan_law import (
    SmoothPanLaw,
    constant_power_gains,
    gains_for_law,
    linear_gains,
    logarithmic_gains,
    trajectory,
)
from pan_law.core import EQUAL_POWER_CENTER_ATTENUATION_DB


class PanLawTest(unittest.TestCase):
    def test_linear_boundaries_and_center(self):
        self.assertEqual(linear_gains(-1.0), gains_for_law("linear", -1.0))
        self.assertEqual(linear_gains(1.0).left, 0.0)
        self.assertEqual(linear_gains(1.0).right, 1.0)
        center = linear_gains(0.0)
        self.assertEqual((center.left, center.right), (0.5, 0.5))
        self.assertAlmostEqual(center.amplitude_sum, 1.0)
        self.assertAlmostEqual(center.power_sum, 0.5)

    def test_constant_power_keeps_power_flat(self):
        for pan in (-1.0, -0.25, 0.0, 0.5, 1.0):
            gains = constant_power_gains(pan)
            self.assertAlmostEqual(gains.power_sum, 1.0)
        center = constant_power_gains(0.0)
        self.assertAlmostEqual(center.left, math.sqrt(0.5))
        self.assertAlmostEqual(center.right, math.sqrt(0.5))
        self.assertAlmostEqual(center.power_sum_db, 0.0)

    def test_logarithmic_taper_and_zero_edges(self):
        gains = logarithmic_gains(0.0)
        expected = math.sqrt(0.5)
        self.assertAlmostEqual(gains.left, expected)
        self.assertAlmostEqual(gains.right, expected)
        self.assertAlmostEqual(gains.power_sum, 1.0)
        self.assertEqual(logarithmic_gains(1.0).left, 0.0)
        self.assertAlmostEqual(logarithmic_gains(1.0).right, 1.0)

    def test_logarithmic_can_model_six_db_center_dip(self):
        gains = logarithmic_gains(
            0.0,
            center_attenuation_db=2.0 * EQUAL_POWER_CENTER_ATTENUATION_DB,
        )
        self.assertAlmostEqual(gains.left, 0.5)
        self.assertAlmostEqual(gains.right, 0.5)
        self.assertAlmostEqual(gains.power_sum, 0.5)

    def test_trajectory_has_requested_shape(self):
        rows = trajectory("linear", steps=5)
        self.assertEqual(len(rows), 5)
        self.assertEqual(rows[0]["pan"], -1.0)
        self.assertEqual(rows[-1]["pan"], 1.0)
        self.assertEqual({row["law"] for row in rows}, {"linear"})

    def test_law_switch_is_continuous_and_reaches_target(self):
        panner = SmoothPanLaw(
            "constant_power",
            sample_rate=100.0,
            transition_seconds=0.04,
        )
        start = panner.process(0.0)
        outputs = [start]
        for _ in range(4):
            outputs.append(panner.process(0.0, "linear"))

        for previous, current in zip(outputs, outputs[1:]):
            self.assertNotEqual(
                (previous.left, previous.right),
                (current.left, current.right),
            )
            self.assertLess(
                math.hypot(
                    current.left - previous.left,
                    current.right - previous.right,
                ),
                0.2,
            )

        self.assertEqual(outputs[-1], linear_gains(0.0))

    def test_switch_continues_from_current_output(self):
        panner = SmoothPanLaw(
            "constant_power",
            sample_rate=100.0,
            transition_seconds=0.02,
        )
        first = panner.process(0.0, "linear")
        second = panner.process(0.0, "logarithmic")
        self.assertLess(
            math.hypot(
                second.left - first.left,
                second.right - first.right,
            ),
            0.2,
        )

    def test_zero_second_transition_reaches_target_in_one_frame(self):
        panner = SmoothPanLaw(
            "constant_power",
            sample_rate=100.0,
            transition_seconds=0.0,
        )
        start = panner.process(0.0)
        output = panner.process(0.0, "linear")
        self.assertNotEqual(output, start)
        self.assertEqual(output, linear_gains(0.0))

    def test_unknown_law_is_rejected_early(self):
        with self.assertRaises(ValueError):
            SmoothPanLaw("not_a_law", sample_rate=100.0)  # type: ignore[arg-type]

    def test_transition_export_includes_start_and_end(self):
        rows = build_transition_rows(
            "constant_power",
            "linear",
            sample_rate=100.0,
            transition_seconds=0.04,
            pan=0.0,
            center_db=EQUAL_POWER_CENTER_ATTENUATION_DB,
            edge_db=-96.0,
        )
        self.assertEqual(len(rows), 5)
        self.assertEqual(rows[0]["frame"], 0)
        self.assertEqual(rows[-1]["frame"], 4)
        self.assertEqual(rows[-1]["left"], 0.5)
        self.assertEqual(rows[-1]["right"], 0.5)

    def test_zero_second_transition_export_has_one_transition_frame(self):
        rows = build_transition_rows(
            "constant_power",
            "linear",
            sample_rate=100.0,
            transition_seconds=0.0,
            pan=0.0,
            center_db=EQUAL_POWER_CENTER_ATTENUATION_DB,
            edge_db=-96.0,
        )
        self.assertEqual(len(rows), 2)
        self.assertEqual(rows[-1]["frame"], 1)
        self.assertEqual(rows[-1]["left"], 0.5)

    def test_csv_writer_round_trips_header(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "transition.csv"
            write_csv(path, ("frame", "left"), [{"frame": 0, "left": 1.0}])
            text = path.read_text(encoding="utf-8")
        self.assertEqual(text.splitlines()[0], "frame,left")


if __name__ == "__main__":
    unittest.main()
