from contextlib import redirect_stderr, redirect_stdout
import io
import json
from pathlib import Path
import tempfile
import unittest

from dialogue_remap.cli import main
from dialogue_remap.edl import parse_edl
from dialogue_remap.mapper import build_plan
from dialogue_remap.writer import OUTPUT_FILES, write_outputs


ROOT = Path(__file__).resolve().parents[1]
EDL = ROOT / "examples" / "recut_v7.edl"
AUDIO = ROOT / "examples" / "dialogue_premix_old.csv"


class WriterAndCliTests(unittest.TestCase):
    def setUp(self):
        self.tempdir = tempfile.TemporaryDirectory()
        self.addCleanup(self.tempdir.cleanup)
        self.out = Path(self.tempdir.name) / "out"

    def test_writes_all_outputs_and_round_trips_edl(self):
        plan = build_plan(EDL, AUDIO, fps=25)
        paths = write_outputs(plan, self.out, title="Recut V7")
        self.assertEqual(set(paths), set(OUTPUT_FILES))
        for path in paths.values():
            self.assertTrue(path.exists(), path)
            self.assertGreater(path.stat().st_size, 0)

        payload = json.loads(paths["migration_plan.json"].read_text(encoding="utf-8"))
        self.assertEqual(payload["schema"], "dialogue-remap-plan/v1")
        self.assertEqual(payload["summary"]["migrated_segments"], 4)
        self.assertTrue(
            all(segment["time_stretch"] == 1.0 for segment in payload["segments"])
        )
        self.assertIn("old_record_in", payload["segments"][0])
        self.assertIn("record_shift_frames", payload["segments"][0])

        migrated = parse_edl(paths["migrated_dialogue.edl"], fps=25)
        self.assertEqual(len(migrated.events), len(plan.segments))
        self.assertTrue(
            all(event.transition == "C" for event in migrated.events)
        )
        report = paths["migration_report.md"].read_text(encoding="utf-8")
        self.assertIn("## Re-record Queue", report)
        self.assertIn("## Remix Queue", report)
        self.assertIn("RERECORD_SOURCE_GAP", report)

    def test_cli_success_and_strict_exit(self):
        stdout = io.StringIO()
        stderr = io.StringIO()
        with redirect_stdout(stdout), redirect_stderr(stderr):
            code = main(
                [
                    "--edl",
                    str(EDL),
                    "--segments",
                    str(AUDIO),
                    "--out",
                    str(self.out),
                ]
            )
        self.assertEqual(code, 0)
        self.assertIn("Migrated 4 segment(s)", stdout.getvalue())

        strict_out = Path(self.tempdir.name) / "strict"
        with redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO()):
            strict_code = main(
                [
                    "--edl",
                    str(EDL),
                    "--segments",
                    str(AUDIO),
                    "--out",
                    str(strict_out),
                    "--strict",
                ]
            )
        self.assertEqual(strict_code, 1)
        self.assertTrue((strict_out / "migration_report.md").exists())

    def test_cli_parse_error_returns_two(self):
        bad = Path(self.tempdir.name) / "bad.csv"
        bad.write_text("id,reel,source_in\nD001,A001,01:00:00:00\n", encoding="utf-8")
        stderr = io.StringIO()
        with redirect_stdout(io.StringIO()), redirect_stderr(stderr):
            code = main(
                [
                    "--edl",
                    str(EDL),
                    "--segments",
                    str(bad),
                    "--out",
                    str(self.out),
                ]
            )
        self.assertEqual(code, 2)
        self.assertIn("error:", stderr.getvalue())


if __name__ == "__main__":
    unittest.main()
