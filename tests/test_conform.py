import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))
sys.path.insert(0, os.path.dirname(__file__))

from exr_conform.cli import main as cli_main
from exr_conform.header import ExrHeaderError, parse_header
from exr_conform.sequence import validate_sequence
from exr_conform.spec import load_spec

from exr_writer import write_exr

SPEC = {
    "aovs": {
        "beauty": {"channels": ["R", "G", "B"], "types": ["half", "float"]},
        "depth": {"channels": [["Z", "depth.Z"]], "types": ["float"]},
        "matte": {"channels": [["A", "matte.A"]], "types": ["half", "float"]},
    }
}

GOOD_CHANNELS = [("R", "half"), ("G", "half"), ("B", "half"),
                 ("Z", "float"), ("A", "half")]


class ConformTestBase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.dir = self.tmp.name
        self.spec_path = os.path.join(self.dir, "spec.json")
        with open(self.spec_path, "w") as fh:
            json.dump(SPEC, fh)
        self.spec = load_spec(self.spec_path)
        self.pattern = os.path.join(self.dir, "shot.####.exr")

    def tearDown(self):
        self.tmp.cleanup()

    def write_frames(self, frames, channels=GOOD_CHANNELS, **kw):
        for f in frames:
            path = os.path.join(self.dir, f"shot.{f:04d}.exr")
            write_exr(path, channels, **kw)


class TestGoodSequence(ConformTestBase):
    def test_clean_sequence_passes(self):
        self.write_frames(range(1001, 1006))
        report = validate_sequence(self.pattern, self.spec)
        self.assertTrue(report.ok, [str(i) for i in report.issues])
        self.assertEqual(report.frame_range, (1001, 1005))

    def test_aov_name_drift_across_frames_is_allowed(self):
        self.write_frames(range(1001, 1004))
        alt = [("R", "half"), ("G", "half"), ("B", "half"),
               ("depth.Z", "float"), ("matte.A", "half")]
        self.write_frames([1004, 1005], channels=alt)
        report = validate_sequence(self.pattern, self.spec)
        self.assertTrue(report.ok, [str(i) for i in report.issues])

    def test_cli_ok(self):
        self.write_frames(range(1001, 1004))
        rc = cli_main([self.pattern, "--spec", self.spec_path])
        self.assertEqual(rc, 0)


class TestBlocking(ConformTestBase):
    def test_missing_matte_blocks(self):
        self.write_frames(range(1001, 1004))
        no_matte = [("R", "half"), ("G", "half"), ("B", "half"),
                    ("Z", "float")]
        self.write_frames([1004], channels=no_matte)
        report = validate_sequence(self.pattern, self.spec)
        self.assertFalse(report.ok)
        self.assertTrue(any("matte" in str(i) for i in report.issues))

    def test_depth_type_conflict_blocks(self):
        self.write_frames(range(1001, 1004))
        bad = [("R", "half"), ("G", "half"), ("B", "half"),
               ("Z", "half"), ("A", "half")]
        self.write_frames([1004], channels=bad)
        report = validate_sequence(self.pattern, self.spec)
        self.assertFalse(report.ok)
        self.assertTrue(any("depth" in str(i) for i in report.issues))

    def test_frame_gap_blocks(self):
        self.write_frames([1001, 1002, 1004, 1005])
        report = validate_sequence(self.pattern, self.spec)
        self.assertFalse(report.ok)
        self.assertEqual(report.missing_frames, [1003])

    def test_datawindow_change_blocks(self):
        self.write_frames(range(1001, 1004))
        self.write_frames([1004], data_window=(0, 0, 959, 539))
        report = validate_sequence(self.pattern, self.spec)
        self.assertFalse(report.ok)
        self.assertTrue(any("dataWindow" in str(i) for i in report.issues))

    def test_cli_blocked_exit_code(self):
        self.write_frames([1001, 1003])
        rc = cli_main([self.pattern, "--spec", self.spec_path])
        self.assertEqual(rc, 1)


class TestCompRef(ConformTestBase):
    def write_comp(self, first=1001, last=1003, pattern=None):
        comp = {
            "sequence": pattern or self.pattern,
            "frame_range": [first, last],
            "required_aovs": ["beauty", "depth", "matte"],
        }
        path = os.path.join(self.dir, "comp.json")
        with open(path, "w") as fh:
            json.dump(comp, fh)
        return path

    def test_comp_ref_satisfied(self):
        self.write_frames(range(1001, 1004))
        comp = self.write_comp()
        rc = cli_main([self.pattern, "--spec", self.spec_path,
                       "--comp", comp])
        self.assertEqual(rc, 0)

    def test_comp_ref_frame_shortfall_blocks(self):
        self.write_frames(range(1001, 1004))
        comp = self.write_comp(first=1001, last=1010)
        rc = cli_main([self.pattern, "--spec", self.spec_path,
                       "--comp", comp])
        self.assertEqual(rc, 1)

    def test_comp_ref_pattern_mismatch_blocks(self):
        self.write_frames(range(1001, 1004))
        comp = self.write_comp(
            pattern=os.path.join(self.dir, "other.####.exr")
        )
        rc = cli_main([self.pattern, "--spec", self.spec_path,
                       "--comp", comp])
        self.assertEqual(rc, 1)


class TestHeaderParser(ConformTestBase):
    def test_parse_good_header(self):
        self.write_frames([1001])
        path = os.path.join(self.dir, "shot.1001.exr")
        header = parse_header(path)
        self.assertEqual(header.width, 1920)
        self.assertEqual(header.height, 1080)
        self.assertEqual(header.channels["Z"].pixel_type, "float")
        self.assertEqual(header.channels["R"].pixel_type, "half")

    def test_bad_magic_rejected(self):
        path = os.path.join(self.dir, "shot.1001.exr")
        with open(path, "wb") as fh:
            fh.write(b"\x00" * 64)
        with self.assertRaises(ExrHeaderError):
            parse_header(path)

    def test_multipart_rejected(self):
        self.write_frames([1001], version=2 | 0x1000)
        path = os.path.join(self.dir, "shot.1001.exr")
        with self.assertRaises(ExrHeaderError):
            parse_header(path)

    def test_empty_sequence_blocks(self):
        report = validate_sequence(self.pattern, self.spec)
        self.assertFalse(report.ok)


if __name__ == "__main__":
    unittest.main()
