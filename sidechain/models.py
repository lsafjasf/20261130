"""Core data model for the sidechain audit bench."""

from __future__ import annotations

from dataclasses import dataclass
from math import isfinite
from typing import Iterable


@dataclass(frozen=True, slots=True)
class Span:
    start_s: float
    end_s: float

    def __post_init__(self) -> None:
        if not (isfinite(self.start_s) and isfinite(self.end_s)):
            raise ValueError("span endpoints must be finite")
        if self.end_s <= self.start_s:
            raise ValueError("span end must be greater than start")

    def contains(self, t: float) -> bool:
        return self.start_s <= t < self.end_s


@dataclass(frozen=True, slots=True)
class SourceRef:
    source_id: str
    gain: float = 1.0

    def __post_init__(self) -> None:
        if not self.source_id:
            raise ValueError("source_id must not be empty")
        if not (isfinite(self.gain) and self.gain > 0.0):
            raise ValueError(f"source gain must be positive, got {self.gain!r}")


@dataclass(frozen=True, slots=True)
class KeyConfig:
    """One sidechain key bus and its detector settings.

    ``release_ms`` is the recovery time after the key falls below threshold.
    ``hold_ms`` delays that recovery, which prevents syllable-rate chattering.
    """

    id: str
    sources: tuple[SourceRef, ...]
    threshold_dbfs: float
    ratio: float = 4.0
    attack_ms: float = 4.0
    hold_ms: float = 35.0
    release_ms: float = 350.0
    range_db: float = 18.0

    def __post_init__(self) -> None:
        if not self.id:
            raise ValueError("key id must not be empty")
        if not self.sources:
            raise ValueError(f"key {self.id!r} needs at least one source")
        if len({ref.source_id for ref in self.sources}) != len(self.sources):
            raise ValueError(f"key {self.id!r} contains duplicate sources")
        if not isfinite(self.threshold_dbfs):
            raise ValueError("threshold must be finite")
        if not isfinite(self.ratio) or self.ratio < 1.0:
            raise ValueError("ratio must be finite and >= 1")
        if not isfinite(self.attack_ms) or self.attack_ms <= 0.0:
            raise ValueError("attack_ms must be positive")
        if not isfinite(self.hold_ms) or self.hold_ms < 0.0:
            raise ValueError("hold_ms must be non-negative")
        if not isfinite(self.release_ms) or self.release_ms <= 0.0:
            raise ValueError("release_ms must be positive")
        if not isfinite(self.range_db) or self.range_db <= 0.0:
            raise ValueError("range_db must be positive")

    @property
    def knee_db(self) -> float:
        """Soft-knee width used by the static gain computer."""
        return 4.0

    @property
    def preset(self) -> str:
        threshold = f"{self.threshold_dbfs:g}"
        release = f"{self.release_ms:g}"
        return f"th{threshold}_rel{release}"


@dataclass(frozen=True, slots=True)
class BankConfig:
    """A set of independent key buses combined by maximum reduction."""

    id: str
    keys: tuple[KeyConfig, ...]

    def __post_init__(self) -> None:
        if not self.id:
            raise ValueError("bank id must not be empty")
        if not self.keys:
            raise ValueError("bank needs at least one key")
        ids = [key.id for key in self.keys]
        if len(set(ids)) != len(ids):
            raise ValueError("bank key ids must be unique")

    def by_id(self, key_id: str) -> KeyConfig:
        for key in self.keys:
            if key.id == key_id:
                return key
        raise KeyError(key_id)


@dataclass(frozen=True, slots=True)
class Scenario:
    dialogue_spans: tuple[Span, ...]
    insert_spans: tuple[Span, ...]
    fx_spans: tuple[Span, ...]

    def __post_init__(self) -> None:
        for name, spans in (
            ("dialogue_spans", self.dialogue_spans),
            ("insert_spans", self.insert_spans),
            ("fx_spans", self.fx_spans),
        ):
            if not spans:
                raise ValueError(f"{name} must not be empty")
            ordered = sorted(spans, key=lambda span: span.start_s)
            if any(a.end_s > b.start_s for a, b in zip(ordered, ordered[1:])):
                raise ValueError(f"{name} must not overlap")

    def is_dialogue(self, t: float) -> bool:
        return any(span.contains(t) for span in self.dialogue_spans)

    def is_insert(self, t: float) -> bool:
        return any(span.contains(t) for span in self.insert_spans)

    def is_fx(self, t: float) -> bool:
        return any(span.contains(t) for span in self.fx_spans)

    def active_spans(self) -> Iterable[Span]:
        yield from self.dialogue_spans
        yield from self.insert_spans
        yield from self.fx_spans
