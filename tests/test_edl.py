from pathlib import Path
import tempfile
import unittest

from dialogue_remap.edl import EdlParseError, parse_edl


EDL_TEXT = """\
TITLE: Recut
FCM: NON-DROP FRAME

001  A001     V     C        01:00:00:00 01:00:02:00 01:00:00:00 01:00:02:00
* FROM CLIP NAME: opening.mov
002  A002     V     D    012 01:10:00:00 01:10:03:00 01:00:02:00 01:00:05:00
* FROM CLIP NAME: reaction.mov
003  A003     A     C        01:20:00:00 01:20:04:00 01:00:05:00 01:00:09:00
"""


class EdlParserTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory()
        self.addCleanup(self.tempdir.cleanup)
        self.path = Path(self.tempdir.name) / "cut.edl"
        self.path.write_text(EDL_TEXT, encoding="utf-8")

    def test_parses_dissolve_and_metadata(self):
        document = parse_edl(self.path, fps=25)
        self.assertEqual(document.title, "Recut")
        self.assertEqual(len(document.events), 3)
        dissolve = document.events[1]
        self.assertEqual(dissolve.transition, "D")
        self.assertEqual(dissolve.transition_frames, 12)
        self.assertEqual(dissolve.clip_name, "reaction.mov")
        self.assertEqual(dissolve.source_duration, 75)

    def test_selects_primary_video_track(self):
        document = parse_edl(self.path, fps=25)
        picture = document.picture_events()
        self.assertEqual([event.event_no for event in picture], [1, 2])

    def test_explicit_track_selection(self):
        document = parse_edl(self.path, fps=25)
        audio = document.picture_events(["A"])
        self.assertEqual([event.event_no for event in audio], [3])

    def test_rejects_malformed_event(self):
        self.path.write_text(
            "001 A001 V C 01:00:00:00 01:00:02:00\n", encoding="utf-8"
        )
        with self.assertRaises(EdlParseError):
            parse_edl(self.path, fps=25)

    def test_infers_drop_frame_from_timecodes(self):
        self.path.write_text(
            "TITLE: DF\n\n"
            "001 A001 V C 01:00:00;00 01:00:01;00 01:00:00;00 01:00:01;00\n",
            encoding="utf-8",
        )
        document = parse_edl(self.path, fps=30)
        self.assertTrue(document.rate.drop_frame)

    def test_drop_frame_header_accepts_colon_timecodes(self):
        self.path.write_text(
            "TITLE: DF\nFCM: DROP FRAME\n\n"
            "001 A001 V C 01:00:00:00 01:00:01:00 01:00:00:00 01:00:01:00\n",
            encoding="utf-8",
        )
        document = parse_edl(self.path, fps=30)
        self.assertTrue(document.rate.drop_frame)
        self.assertEqual(document.rate.format(document.events[0].source_in), "01:00:00;00")


if __name__ == "__main__":
    unittest.main()
