"""Status and report types for snapshot capture/restore verification."""

from __future__ import annotations

from dataclasses import dataclass, field
from enum import Enum


class CheckStatus(str, Enum):
    """Outcome of a single verified item.

    Only ``OK`` counts as success. Every other value, including ``UNKNOWN``,
    means the restored item could not be proven equal to the saved snapshot.
    """

    OK = "ok"
    MISMATCH = "mismatch"
    UNKNOWN = "unknown"
    MISSING = "missing"
    VERSION_MISMATCH = "version_mismatch"
    ERROR = "error"

    @property
    def passed(self) -> bool:
        return self is CheckStatus.OK


@dataclass(frozen=True)
class CheckResult:
    """Verification result for one snapshot entry."""

    kind: str
    name: str
    status: CheckStatus
    detail: str | None = None

    @property
    def passed(self) -> bool:
        return self.status.passed


@dataclass
class PluginRestoreResult:
    """All checks performed for one plugin during a restore."""

    plugin_id: str
    checks: list[CheckResult] = field(default_factory=list)

    @property
    def status(self) -> CheckStatus:
        failures = [check.status for check in self.checks if not check.passed]
        if not failures:
            return CheckStatus.OK
        if CheckStatus.UNKNOWN in failures:
            return CheckStatus.UNKNOWN
        return failures[0]

    @property
    def success(self) -> bool:
        return all(check.passed for check in self.checks)


@dataclass
class RestoreReport:
    """Aggregate result of restoring a whole snapshot."""

    results: list[PluginRestoreResult] = field(default_factory=list)

    @property
    def success(self) -> bool:
        return bool(self.results) and all(
            result.success for result in self.results
        )

    def failed_checks(self) -> list[CheckResult]:
        return [
            check
            for result in self.results
            for check in result.checks
            if not check.passed
        ]
