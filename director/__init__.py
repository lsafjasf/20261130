"""Transactional director-macro engine.

A macro is an ordered, dependency-checked set of switcher actions that runs
as a single transaction: either every step commits and the resulting scene is
verified, or every mutation is rolled back to the last known-complete scene.
"""

from .engine import MacroEngine
from .devices import MockSwitcher
from .models import SceneState, StepStatus, MacroStatus

__all__ = [
    "MacroEngine",
    "MockSwitcher",
    "SceneState",
    "StepStatus",
    "MacroStatus",
]
