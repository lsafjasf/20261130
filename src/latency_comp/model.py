"""Immutable evidence and result types used by reconstruction and playback."""

from __future__ import annotations

from dataclasses import dataclass, field
from math import isfinite
from typing import Mapping, Sequence

from .errors import InvalidLatencyError


def _validate_time(value: float, name: str = "time_seconds") -> float:
    converted = float(value)
    if not isfinite(converted) or converted < 0:
        raise InvalidLatencyError(f"{name} must be finite and non-negative")
    return converted


@dataclass(frozen=True, slots=True)
class ImpulseResponse:
    """A captured impulse response, optionally with its capture sample rate."""

    samples: tuple[float, ...]
    sample_rate: float | None = None
    onset_threshold: float = 0.05

    def __post_init__(self) -> None:
        samples = tuple(float(value) for value in self.samples)
        object.__setattr__(self, "samples", samples)
        if self.sample_rate is not None:
            rate = float(self.sample_rate)
            if not isfinite(rate) or rate <= 0:
                raise InvalidLatencyError("impulse response sample_rate must be positive")
            object.__setattr__(self, "sample_rate", rate)
        threshold = float(self.onset_threshold)
        if not isfinite(threshold) or not 0 < threshold <= 1:
            raise InvalidLatencyError("onset_threshold must be in (0, 1]")
        object.__setattr__(self, "onset_threshold", threshold)

    @classmethod
    def from_samples(
        cls,
        samples: Sequence[float],
        *,
        sample_rate: float | None = None,
        onset_threshold: float = 0.05,
    ) -> "ImpulseResponse":
        return cls(tuple(samples), sample_rate=sample_rate, onset_threshold=onset_threshold)


@dataclass(frozen=True, slots=True)
class LatencyObservation:
    """Latency evidence for one chain at one automation time."""

    time_seconds: float
    declared_samples: float | None = None
    impulse_response: ImpulseResponse | None = None
    note: str = ""

    def __post_init__(self) -> None:
        object.__setattr__(self, "time_seconds", _validate_time(self.time_seconds))
        if self.declared_samples is not None:
            declared = float(self.declared_samples)
            if not isfinite(declared) or declared < 0:
                raise InvalidLatencyError("declared_samples must be finite and non-negative")
            object.__setattr__(self, "declared_samples", declared)


@dataclass(frozen=True, slots=True)
class ChainTimeline:
    """All observations for a named parallel chain."""

    name: str
    observations: tuple[LatencyObservation, ...]

    def __post_init__(self) -> None:
        if not self.name:
            raise InvalidLatencyError("chain name must not be empty")
        ordered = tuple(sorted(self.observations, key=lambda item: item.time_seconds))
        object.__setattr__(self, "observations", ordered)


@dataclass(frozen=True, slots=True)
class LatencyEstimate:
    """Resolved latency plus provenance for diagnostics."""

    samples: float
    declared_samples: float | None
    measured_samples: float | None
    sources: tuple[str, ...]
    disagreement_samples: float = 0.0
    note: str = ""

    @property
    def declaration_missing(self) -> bool:
        return self.declared_samples is None


@dataclass(frozen=True, slots=True)
class CompensationStage:
    """One aligned map segment beginning at an automation boundary."""

    at_seconds: float
    target_latency_samples: float
    delays: Mapping[str, float]
    latencies: Mapping[str, float]
    estimates: Mapping[str, LatencyEstimate]
    transition_seconds: float = 0.0

    def __post_init__(self) -> None:
        object.__setattr__(self, "at_seconds", _validate_time(self.at_seconds))
        object.__setattr__(self, "delays", dict(self.delays))
        object.__setattr__(self, "latencies", dict(self.latencies))
        object.__setattr__(self, "estimates", dict(self.estimates))
        target = float(self.target_latency_samples)
        if not isfinite(target) or target < 0:
            raise InvalidLatencyError("target latency must be finite and non-negative")
        object.__setattr__(self, "target_latency_samples", target)
        for label, values in (("delay", self.delays), ("latency", self.latencies)):
            for name, raw_value in values.items():
                value = float(raw_value)
                if not isfinite(value) or value < 0:
                    raise InvalidLatencyError(
                        f"{label} for chain {name!r} must be finite and non-negative"
                    )
                values[name] = value
        if not isfinite(self.transition_seconds) or self.transition_seconds < 0:
            raise InvalidLatencyError("transition_seconds must be finite and non-negative")


@dataclass(frozen=True, slots=True)
class CompensationMap:
    """A time-ordered set of complete, bus-aligned compensation stages."""

    sample_rate: float
    chains: tuple[str, ...]
    stages: tuple[CompensationStage, ...]
    metadata: Mapping[str, str] = field(default_factory=dict)

    def __post_init__(self) -> None:
        rate = float(self.sample_rate)
        if not isfinite(rate) or rate <= 0:
            raise InvalidLatencyError("sample_rate must be positive")
        object.__setattr__(self, "sample_rate", rate)
        if not self.chains:
            raise InvalidLatencyError("a compensation map needs at least one chain")
        if not self.stages:
            raise InvalidLatencyError("a compensation map needs at least one stage")
        object.__setattr__(self, "chains", tuple(self.chains))
        object.__setattr__(self, "stages", tuple(self.stages))
        object.__setattr__(self, "metadata", dict(self.metadata))
        if self.stages[0].at_seconds != 0.0:
            raise InvalidLatencyError("the first compensation stage must start at 0s")
        previous = -1.0
        for stage in self.stages:
            if stage.at_seconds < previous:
                raise InvalidLatencyError("compensation stages must be time ordered")
            if set(stage.delays) != set(self.chains):
                raise InvalidLatencyError("every stage must contain every chain")
            previous = stage.at_seconds

    def stage_at(self, time_seconds: float) -> CompensationStage:
        """Return the latest stage whose boundary is not after ``time_seconds``."""
        time = _validate_time(time_seconds)
        found = self.stages[0]
        for stage in self.stages:
            if stage.at_seconds > time:
                break
            found = stage
        return found

    @property
    def max_delay_samples(self) -> float:
        return max(
            delay
            for stage in self.stages
            for delay in stage.delays.values()
        )

