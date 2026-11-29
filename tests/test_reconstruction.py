import unittest

from latency_comp import (
    ImpulseResponse,
    InvalidLatencyError,
    LatencyObservation,
    MissingLatencyError,
    build_compensation_map,
    resolve_latency,
)


class LatencyResolutionTests(unittest.TestCase):
    def test_missing_declaration_uses_measured_ir(self):
        ir = ImpulseResponse.from_samples([0, 0, 0, 0, 1, 0])
        estimate = resolve_latency(
            "lookahead",
            LatencyObservation(0.0, impulse_response=ir),
            48_000,
        )
        self.assertEqual(estimate.samples, 4)
        self.assertIsNone(estimate.declared_samples)
        self.assertTrue(estimate.declaration_missing)
        self.assertEqual(estimate.sources, ("impulse_response",))

    def test_missing_declaration_and_ir_is_never_zero(self):
        with self.assertRaises(MissingLatencyError):
            resolve_latency("lookahead", LatencyObservation(1.25), 48_000)

    def test_explicit_zero_report_is_valid(self):
        estimate = resolve_latency(
            "dry",
            LatencyObservation(0.0, declared_samples=0),
            48_000,
        )
        self.assertEqual(estimate.samples, 0)
        self.assertFalse(estimate.declaration_missing)

    def test_report_ir_conflict_chooses_conservative_latency(self):
        ir = ImpulseResponse.from_samples([0] * 12 + [1.0])
        estimate = resolve_latency(
            "chain",
            LatencyObservation(0.0, declared_samples=8, impulse_response=ir),
            48_000,
        )
        self.assertEqual(estimate.samples, 12)
        self.assertEqual(estimate.disagreement_samples, 4)
        self.assertIn("max selected", estimate.note)


class CompensationMapTests(unittest.TestCase):
    def test_automation_rebuilds_complete_bus_alignment(self):
        compensation_map = build_compensation_map(
            1_000,
            {
                "dry": [LatencyObservation(0.0, declared_samples=0)],
                "a": [LatencyObservation(0.0, declared_samples=10)],
                "b": [
                    LatencyObservation(0.0, declared_samples=30),
                    LatencyObservation(1.0, declared_samples=50),
                ],
            },
            transition_seconds=0.1,
        )
        self.assertEqual(len(compensation_map.stages), 2)
        first, second = compensation_map.stages
        self.assertEqual(first.target_latency_samples, 30)
        self.assertEqual(first.delays, {"dry": 30, "a": 20, "b": 0})
        self.assertEqual(second.at_seconds, 1.0)
        self.assertEqual(second.target_latency_samples, 50)
        self.assertEqual(second.delays, {"dry": 50, "a": 40, "b": 0})
        self.assertEqual(second.transition_seconds, 0.1)
        for stage in compensation_map.stages:
            for name in compensation_map.chains:
                self.assertAlmostEqual(
                    stage.latencies[name] + stage.delays[name],
                    stage.target_latency_samples,
                )

    def test_unusable_later_observation_raises_instead_of_reusing_zero(self):
        with self.assertRaises(MissingLatencyError):
            build_compensation_map(
                1_000,
                {
                    "dry": [LatencyObservation(0.0, declared_samples=0)],
                    "fx": [
                        LatencyObservation(0.0, declared_samples=0),
                        LatencyObservation(0.5),
                    ],
                },
            )

    def test_chain_cannot_be_unknown_at_start(self):
        with self.assertRaises(MissingLatencyError):
            build_compensation_map(
                48_000,
                {
                    "dry": [LatencyObservation(0.0, declared_samples=0)],
                    "fx": [LatencyObservation(0.5, declared_samples=32)],
                },
            )

    def test_first_observation_after_zero_is_rejected(self):
        with self.assertRaises(MissingLatencyError):
            build_compensation_map(
                48_000,
                {
                    "fx": [LatencyObservation(0.1, declared_samples=32)],
                },
            )


if __name__ == "__main__":
    unittest.main()

