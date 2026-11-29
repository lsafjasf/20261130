from pathlib import Path
import json
import tempfile
import unittest

from dialogue_remap.segments import SegmentParseError, load_audio_segments
from dialogue_remap.timecode import TimecodeRate


class AudioSegmentParserTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory()
        self.addCleanup(self.tempdir.cleanup)
        self.rate = TimecodeRate(25)

    def write(self, suffix: str, text: str) -> Path:
        path = Path(self.tempdir.name) / f"audio{suffix}"
        path.write_text(text, encoding="utf-8")
        return path

    def test_csv_aliases_and_crossfade_duration(self):
        path = self.write(
            ".csv",
            "event_id,clip_name,source_reel,src_in,src_out,"
            "old_timeline_in,old_timeline_out,xfade_out\n"
            "D001,Opening,A001,01:00:00:00,01:00:02:00,"
            "01:00:00:00,01:00:02:00,12\n",
        )
        document = load_audio_segments(path, self.rate)
        segment = document.segments[0]
        self.assertEqual(segment.id, "D001")
        self.assertEqual(segment.reel, "A001")
        self.assertEqual(segment.source_interval.duration, 50)
        self.assertEqual(segment.fade_out_frames, 12)
        self.assertTrue(segment.crossfade_out)

    def test_json_segments_object(self):
        path = self.write(
            ".json",
            json.dumps(
                {
                    "segments": [
                        {
                            "id": "D001",
                            "name": "Opening",
                            "reel": "A001",
                            "source_in": "01:00:00:00",
                            "source_out": "01:00:02:00",
                        }
                    ]
                }
            ),
        )
        document = load_audio_segments(path, self.rate)
        self.assertEqual(document.segments[0].name, "Opening")

    def test_jsonl(self):
        path = self.write(
            ".jsonl",
            '{"id":"D001","reel":"A001","source_in":"01:00:00:00",'
            '"source_out":"01:00:02:00"}\n',
        )
        document = load_audio_segments(path, self.rate)
        self.assertEqual(document.segments[0].id, "D001")

    def test_missing_source_is_retained_with_warning(self):
        path = self.write(".csv", "id,reel\nD001,A001\n")
        document = load_audio_segments(path, self.rate)
        self.assertIsNone(document.segments[0].source_interval)
        self.assertEqual(len(document.warnings), 1)

    def test_rejects_half_source_range(self):
        path = self.write(".csv", "id,reel,source_in\nD001,A001,01:00:00:00\n")
        with self.assertRaises(SegmentParseError):
            load_audio_segments(path, self.rate)

    def test_rejects_duplicate_ids(self):
        path = self.write(
            ".csv",
            "id,reel,source_in,source_out\n"
            "D001,A001,01:00:00:00,01:00:01:00\n"
            "D001,A001,01:00:01:00,01:00:02:00\n",
        )
        with self.assertRaises(SegmentParseError):
            load_audio_segments(path, self.rate)


if __name__ == "__main__":
    unittest.main()
