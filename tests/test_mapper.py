from pathlib import Path
import tempfile
import unittest

from dialogue_remap.mapper import build_plan


class MapperTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory()
        self.addCleanup(self.tempdir.cleanup)
        self.root = Path(self.tempdir.name)

    def plan(self, edl: str, csv_text: str):
        edl_path = self.root / "new.edl"
        audio_path = self.root / "old.csv"
        edl_path.write_text(edl, encoding="utf-8")
        audio_path.write_text(csv_text, encoding="utf-8")
        return build_plan(edl_path, audio_path, fps=25)

    def test_maps_source_to_shifted_record_position(self):
        plan = self.plan(
            "001 A001 V C 01:00:10:00 01:00:14:00 01:00:00:00 01:00:04:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A001,01:00:12:00,01:00:14:00,01:00:12:00,01:00:14:00\n",
        )
        self.assertEqual(len(plan.segments), 1)
        segment = plan.segments[0]
        self.assertEqual(segment.source.begin, 90_300)
        self.assertEqual(segment.record.begin, 90_050)
        self.assertEqual(segment.record.duration, 50)
        self.assertEqual(segment.time_stretch, 1.0)
        self.assertEqual(segment.status, "migrated")

    def test_drops_event_when_source_is_absent(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:04:00 01:00:00:00 01:00:04:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A999,01:00:00:00,01:00:02:00,01:00:00:00,01:00:02:00\n",
        )
        self.assertFalse(plan.segments)
        self.assertEqual(plan.dropped[0].reason, "source_reel_not_found")
        self.assertEqual(plan.issues[0].action, "rerecord")

    def test_internal_source_gap_is_rerecord_not_stretched(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:04:00 01:00:00:00 01:00:04:00\n"
            "002 A001 V C 01:00:06:00 01:00:07:00 01:00:04:00 01:00:05:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A001,01:00:00:00,01:00:07:00,01:00:00:00,01:00:07:00\n",
        )
        self.assertEqual(len(plan.segments), 2)
        self.assertEqual([s.record.duration for s in plan.segments], [100, 25])
        self.assertTrue(all(s.status == "needs_rerecord" for s in plan.segments))
        self.assertIn("RERECORD_SOURCE_GAP", {issue.code for issue in plan.issues})
        self.assertEqual(
            [s.source.duration for s in plan.segments],
            [s.record.duration for s in plan.segments],
        )

    def test_track_is_trimmed_to_new_cut_not_stretched(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:04:00 01:00:00:00 01:00:04:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A001,01:00:00:00,01:00:10:00,01:00:00:00,01:00:10:00\n",
        )
        self.assertEqual(plan.segments[0].record.duration, 100)
        self.assertEqual(plan.segments[0].source.duration, 100)
        self.assertEqual(plan.issues[0].code, "TRIM_AT_NEW_EDIT_BOUNDARY")

    def test_crossfade_is_reanchored_and_requires_remix(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:03:00 01:00:00:00 01:00:03:00\n"
            "002 A002 V C 01:10:00:00 01:10:03:00 01:00:03:00 01:00:06:00\n",
            "id,reel,source_in,source_out,record_in,record_out,fade_out,fade_in\n"
            "D001,A001,01:00:00:00,01:00:03:00,01:00:00:00,01:00:03:00,12,0\n"
            "D002,A002,01:10:00:00,01:10:03:00,01:00:03:00,01:00:06:00,0,12\n",
        )
        self.assertEqual(len(plan.crossfades), 1)
        candidate = plan.crossfades[0]
        self.assertTrue(candidate.requires_remix)
        self.assertEqual(candidate.duration_frames, 12)
        self.assertIn("REMIX_LEGACY_FADE_OR_CROSSFADE", {
            issue.code for issue in plan.issues
        })

    def test_contiguous_same_source_pieces_are_merged(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:02:00 01:00:00:00 01:00:02:00\n"
            "002 A001 V C 01:00:02:00 01:00:04:00 01:00:02:00 01:00:04:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A001,01:00:00:00,01:00:04:00,01:00:00:00,01:00:04:00\n",
        )
        self.assertEqual(len(plan.segments), 1)
        self.assertEqual(plan.segments[0].edl_events, [1, 2])
        self.assertEqual(plan.segments[0].status, "migrated")

    def test_source_reuse_is_not_guessed(self):
        plan = self.plan(
            "001 A001 V C 01:00:00:00 01:00:02:00 01:00:00:00 01:00:02:00\n"
            "002 A001 V C 01:00:00:00 01:00:02:00 01:00:02:00 01:00:04:00\n",
            "id,reel,source_in,source_out,record_in,record_out\n"
            "D001,A001,01:00:00:00,01:00:02:00,01:00:00:00,01:00:02:00\n",
        )
        self.assertFalse(plan.segments)
        self.assertEqual(plan.dropped[0].reason, "ambiguous_source_reuse")
        self.assertIn("REVIEW_AMBIGUOUS_SOURCE_REUSE", {
            issue.code for issue in plan.issues
        })


if __name__ == "__main__":
    unittest.main()
