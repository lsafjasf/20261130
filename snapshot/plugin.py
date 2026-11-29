"""Plugin protocol used by the snapshot engine.

A plugin exposes three independently verifiable pieces of data:

* enumerable parameters (public, settable values such as gain);
* non-exportable state (hidden/internal values that do not appear in the
  parameter list, e.g. a sampled noise table or an oscillator phase seed);
* the plugin version, which defines how state is interpreted.
"""

from __future__ import annotations

import math
from abc import ABC, abstractmethod
from typing import Any, runtime_checkable, Protocol

from .report import CheckStatus

FLOAT_ABS_TOL = 1e-9
FLOAT_REL_TOL = 1e-9


def values_equal(expected: Any, actual: Any) -> bool:
    """Compare snapshot values, tolerating float round-trip error."""

    if isinstance(expected, float) or isinstance(actual, float):
        if not isinstance(expected, (int, float)) or not isinstance(
            actual, (int, float)
        ):
            return False
        return math.isclose(
            float(expected),
            float(actual),
            abs_tol=FLOAT_ABS_TOL,
            rel_tol=FLOAT_REL_TOL,
        )
    if isinstance(expected, dict) and isinstance(actual, dict):
        if expected.keys() != actual.keys():
            return False
        return all(values_equal(expected[key], actual[key]) for key in expected)
    if isinstance(expected, (list, tuple)) and isinstance(actual, (list, tuple)):
        if len(expected) != len(actual):
            return False
        return all(values_equal(a, b) for a, b in zip(expected, actual))
    return expected == actual


@runtime_checkable
class Plugin(Protocol):
    """Structural interface every plugin must satisfy."""

    plugin_id: str
    plugin_version: str

    def enumerate_parameters(self) -> list[str]: ...

    def get_parameter(self, name: str) -> Any: ...

    def set_parameter(self, name: str, value: Any) -> None: ...

    def export_state(self) -> dict[str, Any]: ...

    def import_state(self, state: dict[str, dict[str, Any]]) -> None: ...

    def verify_state_entry(
        self, name: str, saved: Any, current: Any
    ) -> CheckStatus: ...


class PluginBase(ABC):
    """Convenient base class implementing the default verification rules."""

    plugin_id: str = ""
    plugin_version: str = "0.0.0"

    @abstractmethod
    def enumerate_parameters(self) -> list[str]:
        raise NotImplementedError

    @abstractmethod
    def get_parameter(self, name: str) -> Any:
        raise NotImplementedError

    @abstractmethod
    def set_parameter(self, name: str, value: Any) -> None:
        raise NotImplementedError

    @abstractmethod
    def export_state(self) -> dict[str, Any]:
        raise NotImplementedError

    @abstractmethod
    def import_state(self, state: dict[str, Any]) -> None:
        raise NotImplementedError

    def is_compatible_version(self, saved_version: str) -> bool:
        """Default policy: state is only valid for the exact saved version."""

        return saved_version == self.plugin_version

    def verify_state_entry(
        self, name: str, saved: Any, current: Any
    ) -> CheckStatus:
        """Verify one hidden-state entry.

        Subclasses override this when an entry cannot be compared by value
        (for example opaque random tables). They must return
        ``CheckStatus.UNKNOWN`` rather than ``OK`` when equality cannot be
        established.
        """

        if values_equal(saved, current):
            return CheckStatus.OK
        return CheckStatus.MISMATCH

    def state_entry_names(self) -> list[str]:
        """Names the plugin can verify; defaults to the exported keys."""

        return list(self.export_state().keys())
