import unittest

from latency_comp import (
    AutomationCompensator,
    FrameFormatError,
    LatencyObservation,
    SmoothCompensator,
    build_compensation_map,
)


def impulse_at(index, position):
    return 1.0 if index == position else 0.0


class RuntimeAlignmentTests(unittest.TestCase):
    def test_compensation_aligns_dry_and_wet_impulses(self):
        compensation_map = build_compensation_map(
            48_000,
            {
                "dry": [LatencyObservation(0.0, declared_samples=0)],
                "a": [LatencyObservation(0.0, declared_samples=32)],
                "b": [LatencyObservation(0.0, declared_samples=80)],
            },
        )
        engine = AutomationCompensator(compensation_map)
        bus = []
        per_chain = {"dry": [], "a": [], "b": []}
        for index in range(140):
            output = engine.process(
                {
                    "dry": impulse_at(index, 0),
                    "a": impulse_at(index, 32),
                    "b": impulse_at(index, 80),
                }
            )
            for name, value in output.items():
                per_chain[name].append(value)
            bus.append(sum(output.values()))

        self.assertEqual(
            [index for index, value in enumerate(bus) if abs(value) > 1e-9],
            [80],
        )
        for values in per_chain.values():
            self.assertEqual(
                [index for index, value in enumerate(values) if abs(value) > 1e-9],
                [80],
            )

    def test_later_stage_allocates_enough_delay_memory(self):
        compensation_map = build_compensation_map(
            1_000,
            {
                "a": [LatencyObservation(0.0, declared_samples=0)],
                "b": [
                    LatencyObservation(0.0, declared_samples=10),
                    LatencyObservation(0.1, declared_samples=200),
                ],
            },
            transition_seconds=0.01,
        )
        engine = AutomationCompensator(compensation_map)
        for _ in range(250):
            output = engine.process({"a": 0.0, "b": 0.0})
        self.assertIn("a", output)

    def test_rejects_incomplete_frame(self):
        compensation_map = build_compensation_map(
            48_000,
            {"a": [LatencyObservation(0.0, declared_samples=1)]},
        )
        engine = AutomationCompensator(compensation_map)
        with self.assertRaises(FrameFormatError):
            engine.process({})


class SmoothMigrationTests(unittest.TestCase):
    def test_fractional_delay_interpolates_the_correct_neighbors(self):
        engine = SmoothCompensator(
            ("fx",),
            48_000,
            {"fx": 1.5},
            max_delay_samples=2,
        )
        engine.process({"fx": 1.0})
        output = engine.process({"fx": 0.0})["fx"]
        self.assertAlmostEqual(output, 0.5)

    def test_delay_change_crossfades_without_a_hard_jump(self):
        engine = SmoothCompensator(
            ("fx",),
            48_000,
            {"fx": 0},
            max_delay_samples=8,
            transition_seconds=1 / 1_000,
        )
        engine.configure({"fx": 8}, transition_seconds=0.001)
        outputs = [engine.process({"fx": 1.0})["fx"] for _ in range(48)]
        steps = [
            abs(outputs[index] - outputs[index - 1])
            for index in range(1, len(outputs))
        ]
        self.assertLess(max(steps), 0.06)
        self.assertFalse(engine.is_migrating)
        self.assertEqual(engine.current_delays["fx"], 8)

    def test_retarget_mid_fade_is_coalesced(self):
        engine = SmoothCompensator(
            ("fx",),
            1_000,
            {"fx": 0},
            max_delay_samples=12,
            transition_seconds=0.02,
        )
        engine.configure({"fx": 10}, transition_seconds=0.02)
        for _ in range(5):
            engine.process({"fx": 1.0})
        engine.configure({"fx": 4}, transition_seconds=0.02)
        self.assertTrue(engine.has_pending)
        for _ in range(50):
            engine.process({"fx": 1.0})
        self.assertFalse(engine.is_migrating)
        self.assertFalse(engine.has_pending)
        self.assertEqual(engine.current_delays["fx"], 4)

    def test_runtime_can_align_a_complete_latency_snapshot(self):
        engine = SmoothCompensator(
            ("dry", "a", "b"),
            48_000,
            {"dry": 20, "a": 10, "b": 0},
            max_delay_samples=30,
        )
        engine.configure_latencies(
            {"dry": 0, "a": 30, "b": 10},
            transition_seconds=0,
        )
        self.assertEqual(
            engine.current_delays,
            {"dry": 30, "a": 0, "b": 20},
        )


if __name__ == "__main__":
    unittest.main()

