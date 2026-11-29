import json
import unittest

from latency_comp import (
    compensation_map_from_scenario,
    compensation_map_to_dict,
    render_compensation_text,
)


class ScenarioTests(unittest.TestCase):
    def test_scenario_preserves_missing_declaration_provenance(self):
        compensation_map = compensation_map_from_scenario(
            {
                "sample_rate": 48_000,
                "migration_ms": 25,
                "chains": {
                    "dry": {"declared_samples": 0},
                    "fx": {
                        "events": [
                            {
                                "at_seconds": 0,
                                "impulse_response": [0, 0, 0, 1, 0],
                            }
                        ]
                    },
                },
            }
        )
        stage = compensation_map.stages[0]
        self.assertEqual(stage.delays["dry"], 3)
        self.assertEqual(stage.delays["fx"], 0)
        self.assertEqual(stage.estimates["fx"].sources, ("impulse_response",))

    def test_serialization_contains_alignment_equation_inputs(self):
        compensation_map = compensation_map_from_scenario(
            {
                "sample_rate": 1_000,
                "chains": {
                    "a": {"declared_samples": 4},
                    "b": {"declared_samples": 9},
                },
            }
        )
        payload = compensation_map_to_dict(compensation_map)
        self.assertEqual(payload["stages"][0]["delays"], {"a": 5, "b": 0})
        self.assertIn("estimates", payload["stages"][0])
        text = render_compensation_text(compensation_map)
        self.assertIn("plugin_report", text)
        json.dumps(payload)


if __name__ == "__main__":
    unittest.main()

