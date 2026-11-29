"""Latency-map reconstruction and runtime compensation for parallel chains."""

from .errors import (
    DelayRangeError,
    FrameFormatError,
    ImpulseResponseError,
    InvalidLatencyError,
    LatencyCompensationError,
    MissingLatencyError,
    UnknownChainError,
)
from .impulse import detect_onset, load_impulse_response, measure_latency
from .model import (
    ChainTimeline,
    CompensationMap,
    CompensationStage,
    ImpulseResponse,
    LatencyEstimate,
    LatencyObservation,
)
from .reconstruction import (
    build_compensation_map,
    compensation_delays,
    resolve_latency,
)
from .runtime import AutomationCompensator, SmoothCompensator
from .scenario import (
    compensation_map_from_scenario,
    compensation_map_to_dict,
    load_scenario,
    render_compensation_text,
)

__all__ = [
    "AutomationCompensator",
    "ChainTimeline",
    "CompensationMap",
    "CompensationStage",
    "DelayRangeError",
    "FrameFormatError",
    "ImpulseResponse",
    "ImpulseResponseError",
    "InvalidLatencyError",
    "LatencyCompensationError",
    "LatencyEstimate",
    "LatencyObservation",
    "MissingLatencyError",
    "SmoothCompensator",
    "UnknownChainError",
    "build_compensation_map",
    "compensation_delays",
    "compensation_map_from_scenario",
    "compensation_map_to_dict",
    "detect_onset",
    "load_impulse_response",
    "load_scenario",
    "measure_latency",
    "render_compensation_text",
    "resolve_latency",
]

