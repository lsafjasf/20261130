"""End-to-end tests: per-department reports pass, interfaces must not."""

import os
import unittest

from conform_xcheck.checks import run_checks
from conform_xcheck.graph import build_graph
from conform_xcheck.parsers import load_department

FIXTURES = os.path.join(os.path.dirname(__file__), "..", "fixtures")


def load_all():
    return [
        load_department("edit", os.path.join(FIXTURES, "edit/edl.txt")),
        load_department("media", os.path.join(FIXTURES, "media/manifest.json")),
        load_department("audio", os.path.join(FIXTURES, "audio/stems_qc.json")),
        load_department("subs", os.path.join(FIXTURES, "subs/subs.srt")),
        load_department("vfx", os.path.join(FIXTURES, "vfx/plates.json")),
    ]


class TestPerDepartmentPass(unittest.TestCase):
    """Each department report is internally consistent on its own."""

    def setUp(self):
        self.reports = load_all()

    def test_edit_contiguous(self):
        edit = next(r for r in self.reports if r.dept == "edit")
        shots = sorted(
            (e for e in edit.events if e.kind == "shot"),
            key=lambda e: e.rec_in,
        )
        for prev, nxt in zip(shots, shots[1:]):
            self.assertEqual(prev.rec_out, nxt.rec_in)
        self.assertEqual(edit.meta["program_end"], 480)

    def test_media_clips_valid(self):
        media = next(r for r in self.reports if r.dept == "media")
        for clip in media.events:
            self.assertLess(clip.rec_in, clip.rec_out)

    def test_audio_stems_valid(self):
        audio = next(r for r in self.reports if r.dept == "audio")
        for stem in audio.events:
            self.assertEqual(stem.rec_in, 0)
            self.assertGreater(stem.duration, 0)

    def test_subs_ordered(self):
        subs = next(r for r in self.reports if r.dept == "subs")
        cues = subs.events
        for prev, nxt in zip(cues, cues[1:]):
            self.assertLessEqual(prev.rec_out, nxt.rec_in)
        for cue in cues:
            self.assertLess(cue.rec_in, cue.rec_out)

    def test_vfx_plates_valid(self):
        vfx = next(r for r in self.reports if r.dept == "vfx")
        for plate in vfx.events:
            self.assertGreater(plate.attrs["frame_count"], 0)


class TestInterfaceFailures(unittest.TestCase):
    def setUp(self):
        self.graph = build_graph(load_all())
        self.divergences = run_checks(self.graph)

    def test_graph_links(self):
        rels = [e.rel for e in self.graph.edges]
        self.assertEqual(rels.count("uses"), 4)
        self.assertEqual(rels.count("covers"), 2)

    def test_all_interface_errors_found(self):
        checks = {d.check for d in self.divergences}
        self.assertIn("fps_drift", checks)
        self.assertIn("source_range", checks)
        self.assertIn("stem_coverage", checks)
        self.assertIn("cue_systematic_offset", checks)
        self.assertIn("plate_coverage", checks)

    def test_first_divergence_point(self):
        first = self.divergences[0]
        self.assertEqual(first.rec_in, 120)
        self.assertEqual(first.check, "fps_drift")
        self.assertEqual(first.depts, ("edit", "media"))
        self.assertTrue(first.root_cause)
        self.assertTrue(first.chain)

    def test_divergences_sorted_by_timeline(self):
        frames = [d.rec_in for d in self.divergences]
        self.assertEqual(frames, sorted(frames))


class TestCleanConformPasses(unittest.TestCase):
    """Fixing the five interface errors must yield a clean pass."""

    def test_fixed_reports_pass(self):
        reports = load_all()
        media = next(r for r in reports if r.dept == "media")
        for clip in media.events:
            if clip.event_id == "A002":
                clip.fps = next(r for r in reports if r.dept == "edit").timeline_fps
            if clip.event_id == "A003":
                clip.rec_in -= 48
        audio = next(r for r in reports if r.dept == "audio")
        for stem in audio.events:
            stem.rec_out = 480
        subs = next(r for r in reports if r.dept == "subs")
        for cue in subs.events:
            cue.rec_in -= 50
            cue.rec_out -= 50
        vfx = next(r for r in reports if r.dept == "vfx")
        for plate in vfx.events:
            plate.attrs["frame_count"] = 144
            plate.attrs["head_handle"] = 12
            plate.attrs["tail_handle"] = 12
            if plate.event_id == "SH0002":
                plate.attrs["first_frame_tc"] = "10:59:59:12"

        graph = build_graph(reports)
        self.assertEqual(run_checks(graph), [])


if __name__ == "__main__":
    unittest.main()

