"""Transactional macro execution with dependency gates and scene rollback."""

from __future__ import annotations

import json
from pathlib import Path

from .errors import (
    DirectorError,
    PreconditionFailed,
    RollbackError,
    VerificationFailed,
)
from .models import (
    MacroReport,
    MacroStatus,
    MacroStep,
    SceneState,
    StepResult,
    StepStatus,
)


class MacroEngine:
    """Runs macros as all-or-nothing transactions against a switcher."""

    def __init__(self, switcher, max_attempts: int = 3) -> None:
        if max_attempts < 1:
            raise ValueError("max_attempts must be >= 1")
        self.switcher = switcher
        self.max_attempts = max_attempts
        self._last_complete: SceneState | None = None

    # ------------------------------------------------------------------ load
    @staticmethod
    def load_macro(path: str | Path) -> tuple[str, list[MacroStep]]:
        raw = json.loads(Path(path).read_text(encoding="utf-8"))
        steps = [MacroStep.from_dict(item) for item in raw["steps"]]
        return raw["name"], steps

    # --------------------------------------------------------------- precheck
    def _precheck(self, steps: list[MacroStep]) -> list[StepResult]:
        """Validate definition + live baseline without mutating anything."""
        results: list[StepResult] = []
        names: set[str] = set()
        for index, step in enumerate(steps):
            if step.name in names:
                raise PreconditionFailed(f"duplicate step name: {step.name}")
            names.add(step.name)
            for dep in step.requires:
                if dep not in {s.name for s in steps[:index]}:
                    raise PreconditionFailed(
                        f"step {step.name!r} requires {dep!r}, which is not an "
                        "earlier step in this macro"
                    )
            handler = getattr(self.switcher, step.action, None)
            if not callable(handler):
                raise PreconditionFailed(
                    f"step {step.name!r} calls unknown action {step.action!r}"
                )
            results.append(StepResult(step=step, status=StepStatus.SKIPPED))

        baseline = self.switcher.snapshot()
        if not baseline.is_complete:
            raise PreconditionFailed(
                "baseline scene is already inconsistent: "
                f"program={baseline.program} audio={baseline.audio_source}; "
                "refusing to stack a macro on a broken scene"
            )
        return results

    # ------------------------------------------------------------- execute
    def _verify(self, step: MacroStep, observed: SceneState) -> None:
        for key, expected in step.expect.items():
            actual = getattr(observed, key, None)
            if actual != expected:
                raise VerificationFailed(
                    f"{step.name}: read-back {key}={actual!r}, expected {expected!r}"
                )

    def _run_step(
        self, step: MacroStep, committed: dict[str, StepResult]
    ) -> StepResult:
        """Dependency gate + bounded retry + read-back verification."""
        before = self.switcher.snapshot()

        # Dependency check: every declared predecessor must be committed.
        missing = [d for d in step.requires if d not in committed]
        if missing:
            return StepResult(
                step=step,
                status=StepStatus.FAILED,
                attempts=0,
                before=before,
                detail=f"dependency not satisfied: {', '.join(missing)}",
            )

        handler = getattr(self.switcher, step.action)
        last_error: DirectorError | None = None
        for attempt in range(1, self.max_attempts + 1):
            try:
                handler(**step.params)                 # idempotent command
                observed = self.switcher.snapshot()    # read back real state
                self._verify(step, observed)
                return StepResult(
                    step=step,
                    status=StepStatus.COMMITTED,
                    attempts=attempt,
                    before=before,
                    after=observed,
                    detail="read-back verified"
                    + (f" (recovered after {attempt} attempts)" if attempt > 1 else ""),
                )
            except VerificationFailed as exc:
                # Silent drop / partial application: safe to retry idempotently.
                last_error = exc
            except DirectorError as exc:
                # Transient transport fault (jitter/timeout): retry.
                last_error = exc

        return StepResult(
            step=step,
            status=StepStatus.FAILED,
            attempts=self.max_attempts,
            before=before,
            after=self.switcher.snapshot(),
            detail=f"exhausted {self.max_attempts} attempts: {last_error}",
        )

    # -------------------------------------------------------------- rollback
    def _restore_scene(self, target: SceneState) -> StepStatus:
        """Idempotent restore with bounded retries, verified by read-back."""
        last_error: DirectorError | None = None
        for _ in range(self.max_attempts):
            try:
                self.switcher.restore(target)
                if self.switcher.snapshot() == target:
                    return StepStatus.COMPENSATED
                last_error = VerificationFailed("restore read-back mismatch")
            except DirectorError as exc:
                last_error = exc
        raise RollbackError(f"could not restore {target}: {last_error}")

    # ------------------------------------------------------------------- run
    def run(self, name: str, steps: list[MacroStep]) -> MacroReport:
        baseline = self.switcher.snapshot()

        # Phase 1: precheck. No device state is mutated on failure.
        try:
            results = self._precheck(steps)
        except PreconditionFailed as exc:
            results = [
                StepResult(
                    step=step,
                    status=StepStatus.SKIPPED,
                    detail="前置检查未通过，未向设备发送任何指令",
                )
                for step in steps
            ]
            return MacroReport(
                macro_name=name,
                status=MacroStatus.PRECHECK_FAILED,
                baseline=baseline,
                final=self.switcher.snapshot(),
                results=results,
                failure=str(exc),
            )

        rollback_target = self._last_complete or baseline
        report = MacroReport(
            macro_name=name,
            status=MacroStatus.COMMITTED,
            baseline=baseline,
            final=baseline,
            results=results,
        )

        # Phase 2: ordered execution behind per-step dependency gates.
        committed: dict[str, StepResult] = {}
        failure = ""
        for index, step in enumerate(steps):
            result = self._run_step(step, committed)
            report.results[index] = result
            if result.status != StepStatus.COMMITTED:
                failure = result.detail
                break
            committed[step.name] = result

        # Phase 3a: happy path — whole scene must read back as complete.
        if not failure:
            final = self.switcher.snapshot()
            if final.is_complete:
                self._last_complete = final
                report.final = final
                return report
            failure = (
                "all steps committed but scene is inconsistent: "
                f"program={final.program} audio={final.audio_source}"
            )

        # Phase 3b: rollback to the last fully consistent scene.
        try:
            status = self._restore_scene(rollback_target)
        except RollbackError as exc:
            report.status = MacroStatus.ROLLBACK_FAILED
            report.final = self.switcher.snapshot()
            report.failure = f"{failure} | ROLLBACK FAILED: {exc}"
            return report

        for index, result in enumerate(report.results):
            if result.status == StepStatus.COMMITTED:
                report.results[index] = StepResult(
                    step=result.step,
                    status=status,
                    attempts=result.attempts,
                    detail=result.detail + " | restored to last complete scene",
                    before=result.before,
                    after=self.switcher.snapshot(),
                )
        report.status = MacroStatus.ROLLED_BACK
        report.final = self.switcher.snapshot()
        report.failure = failure
        return report

    @property
    def last_complete_scene(self) -> SceneState | None:
        return self._last_complete
