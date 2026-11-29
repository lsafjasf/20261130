import unittest

from dialogue_remap.timecode import TimecodeRate


class TimecodeRateTests(unittest.TestCase):
    def test_non_drop_round_trip(self):
        rate = TimecodeRate(25)
        for value in ("00:00:00:00", "01:00:00:00", "23:59:59:24"):
            self.assertEqual(rate.format(rate.parse(value)), value)

    def test_drop_frame_round_trip(self):
        rate = TimecodeRate(30, drop_frame=True)
        for value in ("00:00:00;00", "00:00:59;29", "00:01:00;02", "01:00:00;00"):
            self.assertEqual(rate.format(rate.parse(value)), value)

    def test_rejects_non_existent_drop_frame_value(self):
        rate = TimecodeRate(30, drop_frame=True)
        with self.assertRaises(ValueError):
            rate.parse("00:01:00;00")

    def test_duration_accepts_frames_or_timecode(self):
        rate = TimecodeRate(25)
        self.assertEqual(rate.duration("12"), 12)
        self.assertEqual(rate.duration("00:00:00:12"), 12)

    def test_rejects_semicolon_at_non_drop_rate(self):
        with self.assertRaises(ValueError):
            TimecodeRate(25).parse("00:00:00;12")


if __name__ == "__main__":
    unittest.main()
