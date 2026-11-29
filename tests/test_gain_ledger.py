import math
import unittest

from gain_ledger import (
    AuditReport,
    ChannelFader,
    ClipAutomation,
    ClipGain,
    GainLedger,
    MasterTrim,
)
from gain_ledger.ledger import CHAIN_ORDER
from gain_ledger.stages import db_to_linear, linear_to_db

SR = 48000.0


def tone(n, peak=0.9, freq=1000.0):
    return [peak * math.sin(2.0 * math.pi * freq * i / SR) for i in range(n)]


class TestDbConversion(unittest.TestCase):
    def test_roundtrip(self):
        for db in (-60.0, -6.0, 0.0, 3.5, 12.0):
            self.assertAlmostEqual(linear_to_db(db_to_linear(db)), db, places=12)

    def test_zero_gain_is_minus_inf(self):
        self.assertEqual(linear_to_db(0.0), -math.inf)


class TestClipAutomation(unittest.TestCase):
    def test_empty_is_unity(self):
        self.assertEqual(ClipAutomation().gains(4, SR), [1.0] * 4)

    def test_interpolation_in_db_domain(self):
        auto = ClipAutomation([(0.0, 0.0), (1.0, -12.0)])
        self.assertAlmostEqual(auto.db_at(0.5), -6.0)
        self.assertAlmostEqual(auto.db_at(0.25), -3.0)

    def test_edges_are_held(self):
        auto = ClipAutomation([(1.0, -6.0), (2.0, -12.0)])
        self.assertEqual(auto.db_at(0.0), -6.0)
        self.assertEqual(auto.db_at(99.0), -12.0)

    def test_breakpoints_are_sorted(self):
        auto = ClipAutomation([(2.0, -12.0), (1.0, -6.0)])
        self.assertEqual([t for t, _ in auto.breakpoints], [1.0, 2.0])

    def test_duplicate_time_rejected(self):
        with self.assertRaises(ValueError):
            ClipAutomation([(1.0, 0.0), (1.0, -3.0)])


class TestTotalGain(unittest.TestCase):
    def test_total_is_per_sample_product(self):
        n = 512
        ledger = GainLedger(
            clip_gain=ClipGain(-6.0),
            clip_automation=ClipAutomation([(0.0, 0.0), (n / SR, -3.0)]),
            channel_fader=ChannelFader(6.0),
            master_trim=MasterTrim(-0.5),
            sample_rate=SR,
        )
        totals = ledger.total_gains(n)
        per_stage = ledger.stage_gains(n)
        for i in range(n):
            product = 1.0
            for name in CHAIN_ORDER:
                product *= per_stage[name][i]
            self.assertAlmostEqual(totals[i], product, places=15)

    def test_cut_and_boost_cancel(self):
        n = 256
        ledger = GainLedger(
            clip_gain=ClipGain(-6.0),
            channel_fader=ChannelFader(6.0),
            sample_rate=SR,
        )
        for g in ledger.total_gains(n):
            self.assertAlmostEqual(g, 1.0, places=12)


class TestRenderPaths(unittest.TestCase):
    def test_serial_matches_ideal_when_no_node_clips(self):
        n = 480
        source = tone(n, peak=0.5)
        ledger = GainLedger(
            clip_gain=ClipGain(-6.0),
            clip_automation=ClipAutomation([(0.0, 0.0), (n / SR, -2.0)]),
            channel_fader=ChannelFader(6.0),
            master_trim=MasterTrim(-0.5),
            sample_rate=SR,
        )
        report = ledger.audit(source)
        self.assertIsInstance(report, AuditReport)
        self.assertTrue(report.transparent)
        self.assertEqual(report.total_clipped_samples, 0)
        self.assertEqual(report.first_divergent, -1)

    def test_boost_first_clips_and_diverges(self):
        n = 480
        source = tone(n, peak=0.9)
        ledger = GainLedger(
            clip_gain=ClipGain(-6.0),
            channel_fader=ChannelFader(6.0),
            sample_rate=SR,
        )
        bad = ("channel_fader", "clip_gain", "clip_automation", "master_trim")
        report = ledger.audit(source, order=bad)
        self.assertFalse(report.transparent)
        self.assertGreater(report.total_clipped_samples, 0)
        fader_report = report.stages[0]
        self.assertEqual(fader_report.name, "channel_fader")
        self.assertGreater(fader_report.clipped_samples, 0)
        self.assertGreaterEqual(fader_report.first_clip, 0)
        self.assertGreater(report.max_abs_diff, 0.1)

    def test_order_must_be_permutation(self):
        ledger = GainLedger()
        with self.assertRaises(ValueError):
            ledger.render_serial([0.0] * 8, order=("clip_gain",) * 4)

    def test_headroom_is_respected(self):
        source = [0.95] * 64
        ledger = GainLedger(channel_fader=ChannelFader(6.0))
        out, reports = ledger.render_serial(source, headroom=0.5)
        self.assertTrue(all(abs(y) <= 0.5 for y in out))
        self.assertGreater(reports[2].clipped_samples, 0)


if __name__ == "__main__":
    unittest.main()
