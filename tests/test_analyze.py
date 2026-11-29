import os
import unittest

from subbus_audit.analyze import analyze_session
from subbus_audit.models import load_session

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
BROKEN = os.path.join(ROOT, "examples", "session_51.json")
FIXED = os.path.join(ROOT, "examples", "session_51_fixed.json")


def codes(result, subbus=None):
    found = []
    for report in result.subbuses:
        if subbus is not None and report.name != subbus:
            continue
        found.extend(f.code for f in report.findings)
    return found


class BrokenSessionTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.result = analyze_session(load_session(BROKEN))

    def test_peak_still_passes(self):
        self.assertTrue(self.result.peak_pass)
        self.assertLessEqual(self.result.master_peak_dbfs, -1.0)

    def test_dialogue_center_ratio_low(self):
        dia = next(r for r in self.result.subbuses if r.name == "DIA")
        self.assertIsNotNone(dia.dialogue_center_ratio)
        self.assertLess(dia.dialogue_center_ratio, 0.70)
        self.assertIn("DIALOGUE_CENTER_RATIO_LOW", codes(self.result, "DIA"))

    def test_dialogue_in_surround_flagged(self):
        self.assertEqual(codes(self.result, "DIA").count("DIALOGUE_IN_SURROUND"), 2)

    def test_fx_phase_and_coefficient_flagged(self):
        fx_codes = codes(self.result, "FX")
        self.assertIn("SURROUND_POLARITY_MISMATCH", fx_codes)
        self.assertIn("PHASE_OFF_STANDARD", fx_codes)
        self.assertIn("COEFFICIENT_OFF_STANDARD", fx_codes)
        self.assertIn("LFE_FOLDED", fx_codes)

    def test_bg_surround_swap_flagged(self):
        bg_codes = codes(self.result, "BG")
        self.assertEqual(bg_codes.count("SURROUND_SWAP_SUSPECT"), 2)
        self.assertEqual(bg_codes.count("FOLD_LEG_MISSING"), 2)

    def test_music_bus_clean(self):
        self.assertEqual(codes(self.result, "MUS"), [])

    def test_manual_adjustables_collected(self):
        self.assertIn("stem[DIA_PRELAP].channel", self.result.manual_adjustables)
        self.assertIn(
            "subbus[FX].downmix.Rs.phase_R_deg", self.result.manual_adjustables
        )

    def test_worst_severity_error(self):
        self.assertEqual(self.result.worst_severity, "error")


class FixedSessionTest(unittest.TestCase):
    def test_no_findings(self):
        result = analyze_session(load_session(FIXED))
        self.assertEqual(result.findings, [])
        self.assertTrue(result.peak_pass)
        dia = next(r for r in result.subbuses if r.name == "DIA")
        self.assertAlmostEqual(dia.dialogue_center_ratio, 1.0, places=3)


class CenterRatioMathTest(unittest.TestCase):
    def test_center_only_is_fully_centered(self):
        session = load_session(FIXED)
        for stem in session.stems:
            if stem.subbus == "DIA" and stem.channel != "C":
                stem.channel = "C"
        result = analyze_session(session)
        dia = next(r for r in result.subbuses if r.name == "DIA")
        self.assertAlmostEqual(dia.dialogue_center_ratio, 1.0, places=6)


if __name__ == "__main__":
    unittest.main()
