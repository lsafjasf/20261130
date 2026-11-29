import json
import os
import subprocess
import sys
import unittest

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WRAPPER = os.path.join(ROOT, "subbus-audit")
BROKEN = os.path.join(ROOT, "examples", "session_51.json")
FIXED = os.path.join(ROOT, "examples", "session_51_fixed.json")


def run_cli(*args):
    return subprocess.run(
        [sys.executable, WRAPPER, *args],
        capture_output=True,
        text=True,
        cwd=ROOT,
    )


class CliTest(unittest.TestCase):
    def test_broken_session_exit_1(self):
        proc = run_cli(BROKEN)
        self.assertEqual(proc.returncode, 1)
        self.assertIn("DIALOGUE_IN_SURROUND", proc.stdout)
        self.assertIn("达标", proc.stdout)

    def test_fixed_session_exit_0(self):
        proc = run_cli(FIXED)
        self.assertEqual(proc.returncode, 0)
        self.assertIn("未发现问题", proc.stdout)

    def test_json_format(self):
        proc = run_cli(BROKEN, "--format", "json")
        self.assertEqual(proc.returncode, 1)
        payload = json.loads(proc.stdout)
        self.assertEqual(payload["session"], "REEL5_FINAL_51")
        self.assertTrue(payload["master"]["peak_pass"])
        names = {bus["name"] for bus in payload["subbuses"]}
        self.assertEqual(names, {"DIA", "MUS", "FX", "BG"})
        self.assertIn("stem[DIA_PHONE].channel", payload["manual_adjustables"])

    def test_missing_file_exit_2(self):
        proc = run_cli("does-not-exist.json")
        self.assertEqual(proc.returncode, 2)
        self.assertIn("无法读取会话", proc.stderr)


if __name__ == "__main__":
    unittest.main()
