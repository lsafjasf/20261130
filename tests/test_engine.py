import unittest

from director import MacroEngine, MockSwitcher, SceneState
from director.models import MacroStatus, StepStatus


def macro_steps():
    _, steps = MacroEngine.load_macro("macros/cut_camera2.json")
    return steps


class TransactionalMacroTests(unittest.TestCase):
    def test_happy_path_commits_and_verifies_complete_scene(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.COMMITTED)
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM2"))
        self.assertTrue(all(
            r.status == StepStatus.COMMITTED for r in report.results
        ))

    def test_transient_jitter_on_cut_is_retried_and_recovered(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        switcher.inject_faults("cut_to", ["jitter", None])
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.COMMITTED)
        cut_result = report.results[0]
        self.assertEqual(cut_result.status, StepStatus.COMMITTED)
        self.assertEqual(cut_result.attempts, 2)
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM2"))

    def test_silent_drop_is_caught_by_readback_and_retried(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        # ACK looks healthy but CAM2 never reaches program; retry succeeds.
        switcher.inject_faults("cut_to", ["silent_drop", None])
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.COMMITTED)
        self.assertEqual(report.results[0].attempts, 2)
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM2"))

    def test_audio_follow_failure_rolls_camera_back_to_complete_scene(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        switcher.inject_faults("audio_follow", ["jitter", "jitter", "jitter"])
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.ROLLED_BACK)
        # No wrong picture/sound combination left on air.
        self.assertEqual(switcher.snapshot(), SceneState("CAM1", "CAM1"))
        self.assertTrue(switcher.snapshot().is_complete)
        self.assertEqual(report.results[0].status, StepStatus.COMPENSATED)
        self.assertEqual(report.results[1].status, StepStatus.FAILED)

    def test_rollback_restores_last_complete_scene_not_initial_state(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        engine = MacroEngine(switcher)

        # First macro fully commits to CAM2 -> last complete scene = CAM2.
        first = engine.run("m", macro_steps())
        self.assertEqual(first.status, MacroStatus.COMMITTED)
        self.assertEqual(engine.last_complete_scene, SceneState("CAM2", "CAM2"))

        # A second macro failing mid-way must return to CAM2, not CAM1.
        switcher.inject_faults("audio_follow", ["jitter"] * 3)
        second = engine.run("m", macro_steps())
        self.assertEqual(second.status, MacroStatus.ROLLED_BACK)
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM2"))

    def test_precheck_inconsistent_baseline_aborts_without_mutation(self):
        switcher = MockSwitcher(SceneState("CAM2", "CAM1"))  # already broken
        calls_before = len(switcher.calls)
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.PRECHECK_FAILED)
        self.assertEqual(len(switcher.calls), calls_before)
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM1"))

    def test_unknown_dependency_is_rejected_at_precheck(self):
        switcher = MockSwitcher()
        steps = macro_steps()
        steps[1].requires.append("nonexistent_step")
        report = MacroEngine(switcher).run("m", steps)
        self.assertEqual(report.status, MacroStatus.PRECHECK_FAILED)

    def test_unknown_action_is_rejected_at_precheck(self):
        switcher = MockSwitcher()
        steps = macro_steps()
        object.__setattr__(steps[0], "action", "teleport")
        report = MacroEngine(switcher).run("m", steps)
        self.assertEqual(report.status, MacroStatus.PRECHECK_FAILED)

    def test_rollback_failure_is_escalated_for_manual_takeover(self):
        switcher = MockSwitcher(SceneState("CAM1", "CAM1"))
        switcher.inject_faults("audio_follow", ["jitter", "jitter", "jitter"])
        switcher.inject_faults("restore", ["jitter", "jitter", "jitter"])
        report = MacroEngine(switcher).run("m", macro_steps())

        self.assertEqual(report.status, MacroStatus.ROLLBACK_FAILED)
        self.assertIn("ROLLBACK FAILED", report.failure)
        # Broken combination is honestly reported, not hidden as recovered.
        self.assertEqual(switcher.snapshot(), SceneState("CAM2", "CAM1"))


if __name__ == "__main__":
    unittest.main()
