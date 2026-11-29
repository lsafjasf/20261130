import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
EXAMPLE = ROOT / "examples" / "drift_shot.json"


class CliTests(unittest.TestCase):
    def run_cli(self, *arguments):
        return subprocess.run(
            [sys.executable, "-m", "timeline_conform", *arguments],
            cwd=ROOT,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_overflow_report_is_written_and_exits_two(self):
        with tempfile.TemporaryDirectory() as directory:
            output = Path(directory) / "report.json"
            completed = self.run_cli(
                str(EXAMPLE),
                "--no-frame-plans",
                "-o",
                str(output),
            )
            self.assertEqual(completed.returncode, 2, completed.stderr)
            report = json.loads(output.read_text(encoding="utf-8"))
            self.assertFalse(report["validation"]["ok"])
            self.assertEqual(
                report["validation"]["drift_clips"],
                ["drift-01"],
            )
            self.assertGreater(
                report["validation"]["summary"]["issue_count"],
                0,
            )
            self.assertNotIn("frames", report)
            clip = report["clips"][0]
            self.assertEqual(len(clip["safe_area_keyframes"]), 2)
            self.assertEqual(len(clip["layers"][0]["transform_keyframes"]), 2)
            self.assertEqual(len(clip["layers"][0]["text_bounds_keyframes"]), 2)

    def test_allow_overflow_returns_zero(self):
        completed = self.run_cli(
            str(EXAMPLE),
            "--no-frame-plans",
            "--allow-overflow",
        )
        self.assertEqual(completed.returncode, 0, completed.stderr)
        report = json.loads(completed.stdout)
        self.assertFalse(report["validation"]["ok"])

    def test_flat_profile_refusal_exits_three(self):
        completed = self.run_cli(str(EXAMPLE), "--profile", "flat")
        self.assertEqual(completed.returncode, 3)
        error = json.loads(completed.stderr)
        self.assertEqual(error["error"], "flat_render_refused")
        self.assertTrue(error["issues"])


if __name__ == "__main__":
    unittest.main()
