import json
import os
import tempfile
import unittest

from subbus_audit.models import SessionError, load_session

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
EXAMPLE = os.path.join(ROOT, "examples", "session_51.json")


def write_tmp(payload):
    handle = tempfile.NamedTemporaryFile(
        "w", suffix=".json", delete=False, encoding="utf-8"
    )
    with handle:
        json.dump(payload, handle)
    return handle.name


class LoadSessionTest(unittest.TestCase):
    def test_load_example(self):
        session = load_session(EXAMPLE)
        self.assertEqual(session.name, "REEL5_FINAL_51")
        self.assertEqual(session.standard, "loro")
        self.assertEqual(len(session.subbuses), 4)
        self.assertEqual(len(session.stems), 12)
        fx = session.subbus("FX")
        self.assertAlmostEqual(fx.leg("Rs").gain_r, 1.0)
        self.assertAlmostEqual(fx.leg("Rs").phase_r_deg, 180.0)
        self.assertAlmostEqual(session.subbus("DIA").leg("C").gain_l, 0.7071)

    def test_unknown_subbus_reference_rejected(self):
        bad = {
            "subbuses": [{"name": "DIA", "role": "dialogue"}],
            "stems": [{"name": "S1", "subbus": "NOPE", "channel": "C"}],
        }
        path = write_tmp(bad)
        try:
            with self.assertRaises(SessionError):
                load_session(path)
        finally:
            os.unlink(path)

    def test_unknown_channel_rejected(self):
        bad = {
            "subbuses": [
                {"name": "DIA", "role": "dialogue", "downmix": {"Q": {"to_L": 1.0}}}
            ]
        }
        path = write_tmp(bad)
        try:
            with self.assertRaises(SessionError):
                load_session(path)
        finally:
            os.unlink(path)


if __name__ == "__main__":
    unittest.main()
