import unittest

from timeline_conform.geometry import (
    Affine,
    Rect,
    overflow_against_rect,
    transform_rect,
)
from timeline_conform.interpolation import Keyframe, Track, lerp_number


class GeometryTests(unittest.TestCase):
    def test_affine_composition_applies_right_to_left(self):
        move = Affine.translate(10, 20)
        scale = Affine.scale(2, 3)
        combined = move.compose(scale)
        self.assertEqual(combined.apply(4, 5), (18, 35))

    def test_rotated_quad_uses_vertices_not_only_aabb(self):
        rect = Rect(0, 0, 10, 10)
        rotation = Affine(a=0.0, b=1.0, c=-1.0, d=0.0, e=100.0, f=100.0)
        points = transform_rect(rect, rotation)
        self.assertEqual(points[1], (100.0, 110.0))
        self.assertFalse(overflow_against_rect(points, Rect(80, 80, 40, 40)).outside)

    def test_overflow_reports_each_side(self):
        quad = [(90, 90), (120, 90), (120, 110), (90, 110)]
        overflow = overflow_against_rect(quad, Rect(100, 100, 10, 10))
        self.assertEqual(overflow.left, 10)
        self.assertEqual(overflow.right, 10)
        self.assertEqual(overflow.top, 10)
        self.assertEqual(overflow.bottom, 0)
        self.assertEqual(overflow.maximum, 10)

    def test_track_holds_endpoints_and_interpolates(self):
        track = Track(
            (
                Keyframe(0, 0.0),
                Keyframe(10, 100.0),
            ),
            lerp_number,
        )
        self.assertEqual(track.sample(-5), 0.0)
        self.assertEqual(track.sample(5), 50.0)
        self.assertEqual(track.sample(20), 100.0)
        self.assertFalse(track.is_static)


if __name__ == "__main__":
    unittest.main()
