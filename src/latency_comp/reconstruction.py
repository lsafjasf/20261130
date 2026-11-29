"""Fuse latency evidence and turn automation timelines into a compensation map."""

from __future__ import annotations

from collections.abc import Iterable, Mapping
from dataclasses import dataclass
from math import isfinite

from .errors import InvalidLatencyError, MissingLatencyError
from .impulse import measure_latency
from .model import (
    ChainTimeline,
    CompensationMap,
    CompensationStage,
    LatencyEstimate,
    LatencyObservation,
)


def resolve_latency(
    chain: str,
    observation: LatencyObservation,
    sample_rate: float,
) -> LatencyEstimate:
    """Combine report and IR evidence without inventing a zero fallback."""
    if not isfinite(sample_rate) or sample_rate <= 0:
        raise InvalidLatencyError("sample_rate must be positive")
    measured: float | None = None
    if observation.impulse_response is not None:
        measured = measure_latency(observation.impulse_response, sample_rate)

    declared = observation.declared_samples
    if declared is None and measured is None:
        raise MissingLatencyError(chain, observation.time_seconds)

    sources: list[str] = []
    if declared is not None:
        sources.append("plugin_report")
    if measured is not None:
        sources.append("impulse_response")

    if declared is None:
        resolved = measured
        note = "plugin declaration missing; IR used"
    elif measured is None:
        resolved = declared
        note = observation.note
    else:
        resolved = max(declared, measured)
        note = observation.note
        if declared != measured:
            note = (
                "report/IR mismatch; conservative max selected "
                f"(report={declared:g}, IR={measured:g})"
            )

    assert resolved is not None
    disagreement = (
        abs(declared - measured)
        if declared is not None and measured is not None
        else 0.0
    )
    return LatencyEstimate(
        samples=resolved,
        declared_samples=declared,
        measured_samples=measured,
        sources=tuple(sources),
        disagreement_samples=disagreement,
        note=note,
    )


@dataclass(slots=True)
class _TimelineState:
    timeline: ChainTimeline
    next_index: int = 0


def _coerce_timeline(
    name: str,
    value: ChainTimeline | Iterable[LatencyObservation],
) -> ChainTimeline:
    if isinstance(value, ChainTimeline):
        if value.name != name:
            raise InvalidLatencyError(
                f"timeline key {name!r} does not match chain name {value.name!r}"
            )
        return value
    return ChainTimeline(name=name, observations=tuple(value))


def compensation_delays(
    latencies: Mapping[str, float],
) -> tuple[float, dict[str, float]]:
    """Return ``(target, delays)`` for a complete set of chain latencies."""
    if not latencies:
        raise InvalidLatencyError("at least one chain latency is required")
    resolved: dict[str, float] = {}
    for name, raw_latency in latencies.items():
        latency = float(raw_latency)
        if not isfinite(latency) or latency < 0:
            raise InvalidLatencyError(
                f"latency for chain {name!r} must be finite and non-negative"
            )
        resolved[name] = latency
    target = max(resolved.values())
    delays = {
        name: max(0.0, target - latency)
        for name, latency in resolved.items()
    }
    return target, delays


def build_compensation_map(
    sample_rate: float,
    chains: Mapping[str, ChainTimeline | Iterable[LatencyObservation]],
    *,
    transition_seconds: float = 0.02,
    metadata: Mapping[str, str] | None = None,
) -> CompensationMap:
    """Build complete bus-aligned stages along the union of automation times.

    A chain keeps its last resolved latency until a new observation arrives.
    An observation with neither a declaration nor a usable IR is an error, even
    if an older value exists: stale compensation is unsafe after a latency change.
    """
    if not isfinite(sample_rate) or sample_rate <= 0:
        raise InvalidLatencyError("sample_rate must be positive")
    if not isfinite(transition_seconds) or transition_seconds < 0:
        raise InvalidLatencyError("transition_seconds must be finite and non-negative")
    if not chains:
        raise InvalidLatencyError("at least one chain is required")

    states: list[_TimelineState] = []
    for name, raw_timeline in chains.items():
        timeline = _coerce_timeline(name, raw_timeline)
        times = [item.time_seconds for item in timeline.observations]
        if len(times) != len(set(times)):
            raise InvalidLatencyError(f"chain {name!r} has duplicate observation times")
        state = _TimelineState(timeline=timeline)
        states.append(state)

    event_times = sorted(
        {
            observation.time_seconds
            for state in states
            for observation in state.timeline.observations
        }
    )
    if not event_times:
        raise MissingLatencyError(states[0].timeline.name, 0.0, "no observations")

    estimates: dict[str, LatencyEstimate] = {}
    latencies: dict[str, float] = {}
    stages: list[CompensationStage] = []
    chain_names = tuple(chains.keys())
    previous_delays: dict[str, float] | None = None

    # Every automation boundary is evaluated after applying observations that
    # occur exactly at that boundary.
    evaluation_times = event_times
    if event_times[0] > 0.0:
        evaluation_times = [0.0, *event_times]
    if evaluation_times[0] > 0.0:
        raise InvalidLatencyError("the first automation boundary must be at 0s")

    for at_seconds in evaluation_times:
        for state in states:
            name = state.timeline.name
            observations = state.timeline.observations
            while (
                state.next_index < len(observations)
                and observations[state.next_index].time_seconds <= at_seconds
            ):
                observation = observations[state.next_index]
                estimates[name] = resolve_latency(name, observation, sample_rate)
                latencies[name] = estimates[name].samples
                state.next_index += 1
            if name not in latencies:
                raise MissingLatencyError(
                    name,
                    at_seconds,
                    "no latency observation at or before this automation time",
                )

        target, delays = compensation_delays(latencies)
        if previous_delays is None or any(
            abs(delays[name] - previous_delays[name]) > 1e-9
            for name in chain_names
        ):
            stages.append(
                CompensationStage(
                    at_seconds=at_seconds,
                    target_latency_samples=target,
                    delays=delays,
                    latencies=dict(latencies),
                    estimates=dict(estimates),
                    transition_seconds=0.0 if not stages else transition_seconds,
                )
            )
            previous_delays = delays

    return CompensationMap(
        sample_rate=sample_rate,
        chains=chain_names,
        stages=tuple(stages),
        metadata={
            "target_policy": "maximum_chain_latency",
            "evidence_policy": "conservative_max(report,impulse_response)",
            "unknown_latency_policy": "error",
            **dict(metadata or {}),
        },
    )

