"""JSON scenario parsing and inspectable compensation-map serialization."""

from __future__ import annotations

import json
from collections.abc import Mapping, Sequence
from pathlib import Path
from typing import Any

from .errors import InvalidLatencyError
from .impulse import load_impulse_response
from .model import (
    CompensationMap,
    ImpulseResponse,
    LatencyObservation,
)
from .reconstruction import build_compensation_map


def _observation_from_dict(
    value: Mapping[str, Any],
    *,
    base_dir: Path | None,
    default_time: float,
    project_sample_rate: float,
) -> LatencyObservation:
    at_key = next(
        (key for key in ("at_seconds", "time_seconds", "at") if key in value),
        None,
    )
    at_seconds = float(value[at_key]) if at_key is not None else default_time
    declared = value.get("declared_samples")
    if declared is None and "declared_latency_samples" in value:
        declared = value["declared_latency_samples"]
    if declared is None and "lookahead_samples" in value:
        declared = value["lookahead_samples"]
    if declared is None and "declared_latency_ms" in value:
        rate = float(
            value.get(
                "declared_sample_rate",
                value.get("sample_rate", project_sample_rate),
            )
        )
        if rate <= 0:
            raise InvalidLatencyError("declared_latency_ms requires a positive sample rate")
        declared = float(value["declared_latency_ms"]) * rate / 1000.0

    ir_value = value.get("impulse_response")
    impulse: ImpulseResponse | None = None
    if ir_value is not None:
        if isinstance(ir_value, str):
            path = Path(ir_value)
            if not path.is_absolute() and base_dir is not None:
                path = base_dir / path
            impulse = load_impulse_response(
                path,
                onset_threshold=float(value.get("onset_threshold", 0.05)),
            )
        elif isinstance(ir_value, Sequence):
            impulse = ImpulseResponse.from_samples(
                [float(item) for item in ir_value],
                sample_rate=(
                    float(value["ir_sample_rate"])
                    if "ir_sample_rate" in value
                    else None
                ),
                onset_threshold=float(value.get("onset_threshold", 0.05)),
            )
        else:
            raise InvalidLatencyError("impulse_response must be a WAV path or sample list")

    return LatencyObservation(
        time_seconds=at_seconds,
        declared_samples=declared,
        impulse_response=impulse,
        note=str(value.get("note", "")),
    )


def compensation_map_from_scenario(
    scenario: Mapping[str, Any],
    *,
    base_dir: str | Path | None = None,
) -> CompensationMap:
    """Build a map from a scenario dictionary without filling absent reports."""
    if "sample_rate" not in scenario:
        raise InvalidLatencyError("scenario requires sample_rate")
    sample_rate = float(scenario["sample_rate"])
    if "transition_seconds" in scenario:
        transition = float(scenario["transition_seconds"])
    else:
        transition = float(scenario.get("migration_ms", 20.0)) / 1000.0

    raw_chains = scenario.get("chains")
    if not isinstance(raw_chains, Mapping) or not raw_chains:
        raise InvalidLatencyError("scenario requires a non-empty chains object")
    root = Path(base_dir) if base_dir is not None else None
    observations: dict[str, tuple[LatencyObservation, ...]] = {}
    for chain, raw_chain in raw_chains.items():
        if isinstance(raw_chain, Mapping):
            if "events" in raw_chain or "observations" in raw_chain:
                events = raw_chain.get("events", raw_chain.get("observations"))
            else:
                events = [raw_chain]
        else:
            events = raw_chain
        if not isinstance(events, Sequence) or isinstance(events, (str, bytes)):
            raise InvalidLatencyError(f"chain {chain!r} events must be a list")
        parsed = tuple(
            _observation_from_dict(
                item,
                base_dir=root,
                default_time=0.0,
                project_sample_rate=sample_rate,
            )
            for item in events
            if isinstance(item, Mapping)
        )
        if len(parsed) != len(events):
            raise InvalidLatencyError(f"chain {chain!r} has a non-object event")
        observations[str(chain)] = parsed

    metadata = {
        str(key): str(value)
        for key, value in dict(scenario.get("metadata", {})).items()
    }
    return build_compensation_map(
        sample_rate,
        observations,
        transition_seconds=transition,
        metadata=metadata,
    )


def load_scenario(path: str | Path) -> CompensationMap:
    scenario_path = Path(path)
    with scenario_path.open("r", encoding="utf-8") as handle:
        payload = json.load(handle)
    if not isinstance(payload, Mapping):
        raise InvalidLatencyError("scenario root must be a JSON object")
    return compensation_map_from_scenario(payload, base_dir=scenario_path.parent)


def compensation_map_to_dict(compensation_map: CompensationMap) -> dict[str, Any]:
    return {
        "sample_rate": compensation_map.sample_rate,
        "chains": list(compensation_map.chains),
        "metadata": dict(compensation_map.metadata),
        "stages": [
            {
                "at_seconds": stage.at_seconds,
                "target_latency_samples": stage.target_latency_samples,
                "transition_seconds": stage.transition_seconds,
                "delays": dict(stage.delays),
                "latencies": dict(stage.latencies),
                "estimates": {
                    name: {
                        "samples": estimate.samples,
                        "declared_samples": estimate.declared_samples,
                        "measured_samples": estimate.measured_samples,
                        "sources": list(estimate.sources),
                        "disagreement_samples": estimate.disagreement_samples,
                        "note": estimate.note,
                    }
                    for name, estimate in stage.estimates.items()
                },
            }
            for stage in compensation_map.stages
        ],
    }


def render_compensation_text(compensation_map: CompensationMap) -> str:
    """Render one row per chain and stage as a compact alignment map."""
    lines = [
        f"Compensation map @ {compensation_map.sample_rate:g} Hz",
        "time_s     target  chain             latency  delay  evidence",
    ]
    for stage in compensation_map.stages:
        for name in compensation_map.chains:
            estimate = stage.estimates[name]
            sources = "+".join(estimate.sources)
            lines.append(
                f"{stage.at_seconds:9.6f}  {stage.target_latency_samples:6.1f}  "
                f"{name:<16}  {stage.latencies[name]:7.1f}  "
                f"{stage.delays[name]:5.1f}  {sources}"
            )
    return "\n".join(lines)

