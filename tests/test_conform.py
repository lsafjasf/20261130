import copy
import unittest

from timeline_conform import (
    Affine,
    FlatRenderRefused,
    InputValidationError,
    UnsupportedEffectError,
    conform_timeline,
)


def make_timeline(
    *,
    safe_keyframes=None,
    transform_keyframes=None,
    text_keyframes=None,
    effects=None,
    kind="title",
):
    safe_keyframes = safe_keyframes or [
        {"frame": 0, "rect": [100, 100, 1720, 880]}
    ]
    transform_keyframes = transform_keyframes or [
        {"frame": 0, "translate": [200, 200]}
    ]
    text_keyframes = text_keyframes or [
        {"frame": 0, "rect": [0, 0, 400, 100]}
    ]
    layer = {
        "id": "title-1",
        "kind": kind,
        "text": "hello",
        "start_frame": 0,
        "end_frame": 100,
        "text_bounds": {"keyframes": text_keyframes},
        "transform": {"keyframes": transform_keyframes},
        "effects": effects or [],
    }
    return {
        "version": 1,
        "fps": 25,
        "width": 1920,
        "height": 1080,
        "clips": [
            {
                "id": "clip-1",
                "start_frame": 0,
                "end_frame": 100,
                "safe_area": {"keyframes": safe_keyframes},
                "layers": [layer],
            }
        ],
    }


class ConformTests(unittest.TestCase):
    def test_static_title_preserves_geometry_per_frame(self):
        result = conform_timeline(make_timeline())
        self.assertTrue(result.ok)
        self.assertEqual(result.drift_clips, ())
        document = result.to_dict()
        self.assertEqual(document["output"]["frame_count"], 100)
        frame = document["frames"][0]
        layer = frame["clips"][0]["layers"][0]
        self.assertEqual(layer["transform"], [1.0, 0.0, 0.0, 1.0, 200.0, 200.0])
        self.assertEqual(layer["text_quads"][0][0], [200.0, 200.0])
        self.assertFalse(layer["containment"]["safe_area"][0]["outside"])

    def test_moving_safe_area_reports_overflow_interval(self):
        timeline = make_timeline(
            safe_keyframes=[
                {"frame": 0, "rect": [100, 100, 1720, 880]},
                {"frame": 30, "rect": [400, 100, 1000, 880]},
            ],
            transform_keyframes=[{"frame": 0, "translate": [1100, 500]}],
        )
        result = conform_timeline(timeline)
        self.assertFalse(result.ok)
        self.assertEqual(result.drift_clips, ("clip-1",))
        issue = result.document["validation"]["issues"][0]
        self.assertEqual(issue["code"], "safe_area_overflow")
        self.assertEqual(issue["frame_start"], 23)
        self.assertEqual(issue["frame_end"], 99)
        self.assertGreater(issue["max_overflow_px"], 99)
        self.assertTrue(issue["drift"])

    def test_output_resolution_scales_safe_area_and_transform(self):
        result = conform_timeline(make_timeline(), width=3840, height=2160)
        frame = result.document["frames"][0]
        clip = frame["clips"][0]
        layer = clip["layers"][0]
        self.assertEqual(clip["safe_area"], [200.0, 200.0, 3440.0, 1760.0])
        self.assertEqual(layer["transform"], [2.0, 0.0, 0.0, 2.0, 400.0, 400.0])
        self.assertEqual(layer["text_quads"][0][0], [400.0, 400.0])
        self.assertEqual(layer["text_bounds_local"][0], [0.0, 0.0, 400.0, 100.0])

    def test_output_fps_retimes_and_samples_between_keys(self):
        timeline = make_timeline(
            transform_keyframes=[
                {"frame": 0, "translate": [200, 200]},
                {"frame": 100, "translate": [400, 400]},
            ]
        )
        result = conform_timeline(timeline, fps=50)
        document = result.to_dict()
        self.assertEqual(document["output"]["frame_count"], 200)
        matrix = document["frames"][1]["clips"][0]["layers"][0]["transform"]
        self.assertEqual(matrix[4], 201.0)
        self.assertEqual(matrix[5], 201.0)

    def test_flat_profile_refuses_dynamic_geometry(self):
        timeline = make_timeline(
            safe_keyframes=[
                {"frame": 0, "rect": [100, 100, 1720, 880]},
                {"frame": 99, "rect": [300, 150, 1200, 700]},
            ],
            transform_keyframes=[
                {"frame": 0, "translate": [200, 200]},
                {"frame": 99, "translate": [300, 300]},
            ],
            text_keyframes=[
                {"frame": 0, "rect": [0, 0, 400, 100]},
                {"frame": 99, "rect": [0, 0, 500, 120]},
            ],
        )
        with self.assertRaises(FlatRenderRefused) as caught:
            conform_timeline(timeline, profile="flat")
        codes = {issue.code for issue in caught.exception.issues}
        self.assertEqual(
            codes,
            {
                "dynamic_safe_area",
                "dynamic_layer_transform",
                "dynamic_text_bounds",
            },
        )

    def test_flat_profile_accepts_static_timeline(self):
        result = conform_timeline(make_timeline(), profile="flat")
        self.assertEqual(result.document["profile"], "flat")
        self.assertTrue(result.ok)

    def test_unknown_effect_is_rejected(self):
        timeline = make_timeline(
            effects=[{"kind": "mystery_fx", "dynamic": True}]
        )
        with self.assertRaises(UnsupportedEffectError):
            conform_timeline(timeline, profile="procedural")

    def test_flat_profile_refuses_dynamic_effect(self):
        timeline = make_timeline(
            effects=[{"kind": "opacity", "dynamic": True}]
        )
        with self.assertRaises(FlatRenderRefused) as caught:
            conform_timeline(timeline, profile="flat")
        self.assertEqual(caught.exception.issues[0].code, "dynamic_effect")

    def test_mesh_warp_is_layered_unsupported_but_procedural_allowed(self):
        timeline = make_timeline(
            effects=[{"kind": "mesh_warp", "params": {"strength": 0.2}}]
        )
        with self.assertRaises(UnsupportedEffectError):
            conform_timeline(timeline, profile="layered")
        result = conform_timeline(timeline, profile="procedural")
        self.assertTrue(result.ok)
        self.assertEqual(
            result.document["clips"][0]["layers"][0]["effects"][0]["kind"],
            "mesh_warp",
        )

    def test_title_without_text_bounds_is_rejected(self):
        timeline = make_timeline()
        del timeline["clips"][0]["layers"][0]["text_bounds"]
        with self.assertRaises(InputValidationError):
            conform_timeline(timeline)

    def test_text_region_counts_must_match(self):
        timeline = make_timeline(
            text_keyframes=[
                {"frame": 0, "rects": [[0, 0, 100, 100]]},
                {"frame": 99, "rects": [[0, 0, 100, 100], [0, 100, 100, 100]]},
            ]
        )
        with self.assertRaises(InputValidationError):
            conform_timeline(timeline)

    def test_detects_specific_overflowing_region(self):
        timeline = make_timeline(
            safe_keyframes=[{"frame": 0, "rect": [200, 200, 800, 600]}],
            transform_keyframes=[{"frame": 0, "translate": [300, 250]}],
            text_keyframes=[
                {
                    "frame": 0,
                    "rects": [[0, 0, 100, 100], [0, 700, 100, 100]],
                }
            ],
            kind="subtitle",
        )
        result = conform_timeline(timeline)
        self.assertEqual(len(result.violations), 100)
        self.assertEqual({item.region for item in result.violations}, {1})

    def test_frame_overflow_is_separate_from_safe_area_overflow(self):
        timeline = make_timeline(
            safe_keyframes=[{"frame": 0, "rect": [-200, -200, 2600, 1500]}],
            transform_keyframes=[{"frame": 0, "translate": [2000, 500]}],
        )
        result = conform_timeline(timeline)
        codes = {item.code for item in result.violations}
        self.assertIn("frame_overflow", codes)
        self.assertNotIn("safe_area_overflow", codes)

    def test_repeated_keyframes_are_still_static(self):
        timeline = make_timeline(
            transform_keyframes=[
                {"frame": 0, "translate": [200, 200]},
                {"frame": 99, "translate": [200, 200]},
            ]
        )
        result = conform_timeline(timeline, profile="flat")
        self.assertTrue(result.ok)

    def test_scale_matrix_migration_can_introduce_nonuniform_skew(self):
        timeline = make_timeline(
            transform_keyframes=[
                {
                    "frame": 0,
                    "translate": [100, 100],
                    "scale": [2, 1],
                    "rotate_deg": 45,
                }
            ]
        )
        result = conform_timeline(timeline, width=3840, height=1080)
        matrix = result.document["frames"][0]["clips"][0]["layers"][0]["transform"]
        reconstructed = Affine(*matrix)
        self.assertAlmostEqual(reconstructed.a, 2 * 2 ** 0.5, places=5)
        self.assertAlmostEqual(reconstructed.b, 2 ** 0.5, places=5)

    def test_input_dictionary_is_not_mutated(self):
        timeline = make_timeline()
        before = copy.deepcopy(timeline)
        conform_timeline(timeline, width=960, height=540)
        self.assertEqual(timeline, before)

    def test_invalid_output_dimensions_raise_structured_error(self):
        with self.assertRaises(InputValidationError):
            conform_timeline(make_timeline(), width=0)
        with self.assertRaises(InputValidationError):
            conform_timeline(make_timeline(), fps=0)


if __name__ == "__main__":
    unittest.main()
