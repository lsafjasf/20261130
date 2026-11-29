"""Structured errors raised by the conform engine."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Any


@dataclass(frozen=True)
class ConformIssue:
    code: str
    message: str
    path: str = ""
    clip_id: str | None = None
    layer_id: str | None = None
    frame: int | None = None
    details: dict[str, Any] | None = None

    def to_dict(self) -> dict[str, Any]:
        result: dict[str, Any] = {"code": self.code, "message": self.message}
        if self.path:
            result["path"] = self.path
        if self.clip_id is not None:
            result["clip_id"] = self.clip_id
        if self.layer_id is not None:
            result["layer_id"] = self.layer_id
        if self.frame is not None:
            result["frame"] = self.frame
        if self.details:
            result["details"] = self.details
        return result


class ConformError(Exception):
    """Base class for user-facing conform failures."""

    code = "conform_error"

    def __init__(self, message: str, issues: list[ConformIssue] | None = None):
        super().__init__(message)
        self.message = message
        self.issues = issues or []

    def to_dict(self) -> dict[str, Any]:
        return {
            "error": self.code,
            "message": self.message,
            "issues": [issue.to_dict() for issue in self.issues],
        }


class InputValidationError(ConformError):
    code = "invalid_timeline"


class FlatRenderRefused(ConformError):
    """Raised when flattening would discard animation that cannot be expressed."""

    code = "flat_render_refused"


class UnsupportedEffectError(ConformError):
    code = "unsupported_effect"
