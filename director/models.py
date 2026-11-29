"""Immutable scene snapshots, per-step results and the transaction report."""

from __future__ import annotations

from dataclasses import dataclass, field, replace
from enum import Enum
from typing import Any


class StepStatus(str, Enum):
    SKIPPED = "SKIPPED"                 # dependency gate did not pass
    RETRYING = "RETRYING"               # transient fault, attempt in progress
    COMMITTED = "COMMITTED"             # action applied and read back OK
    FAILED = "FAILED"                   # exhausted retries / hard error
    COMPENSATED = "COMPENSATED"         # undone during rollback
    COMPENSATE_FAILED = "COMPENSATE_FAILED"


class MacroStatus(str, Enum):
    PRECHECK_FAILED = "PRECHECK_FAILED"  # never mutated any device state
    COMMITTED = "COMMITTED"              # all steps committed, scene verified
    ROLLED_BACK = "ROLLED_BACK"          # failure restored to last scene
    ROLLBACK_FAILED = "ROLLBACK_FAILED"  # compensation failed, manual needed


@dataclass(frozen=True)
class SceneState:
    """A point-in-time, read-back snapshot of the on-air scene.

    ``program`` is the live camera, ``audio_source`` the audio-follow source.
    A scene is *complete* only when the two agree; a mismatched pair is the
    exact wrong picture/sound combination this engine must never leave on air.
    """

    program: str
    audio_source: str

    @property
    def is_complete(self) -> bool:
        return self.program == self.audio_source

    def to_dict(self) -> dict[str, str]:
        return {"program": self.program, "audio_source": self.audio_source}


@dataclass(frozen=True)
class MacroStep:
    """One declarative action in a macro definition."""

    name: str
    action: str                          # switcher operation to invoke
    params: dict[str, Any]
    requires: list[str] = field(default_factory=list)   # prior step names
    expect: dict[str, Any] = field(default_factory=dict)  # read-back contract
    compensation: dict[str, Any] | None = None

    @classmethod
    def from_dict(cls, raw: dict[str, Any]) -> "MacroStep":
        return cls(
            name=raw["name"],
            action=raw["action"],
            params=dict(raw.get("params", {})),
            requires=list(raw.get("requires", [])),
            expect=dict(raw.get("expect", {})),
            compensation=raw.get("compensation"),
        )


@dataclass
class StepResult:
    """Execution trace entry for a single macro step."""

    step: MacroStep
    status: StepStatus
    attempts: int = 0
    detail: str = ""
    before: SceneState | None = None
    after: SceneState | None = None

    def as_row(self) -> dict[str, Any]:
        return {
            "step": self.step.name,
            "action": self.step.action,
            "status": self.status.value,
            "attempts": self.attempts,
            "detail": self.detail,
            "before": self.before.to_dict() if self.before else None,
            "after": self.after.to_dict() if self.after else None,
        }


@dataclass
class MacroReport:
    """Full transaction outcome, including every step's execution result."""

    macro_name: str
    status: MacroStatus
    baseline: SceneState
    final: SceneState
    results: list[StepResult] = field(default_factory=list)
    failure: str = ""

    def committed_steps(self) -> list[StepResult]:
        return [r for r in self.results if r.status == StepStatus.COMMITTED]

    def replace_result(self, name: str, **changes: Any) -> None:
        for index, result in enumerate(self.results):
            if result.step.name == name:
                self.results[index] = replace(result, **changes)
                return
        raise KeyError(name)
