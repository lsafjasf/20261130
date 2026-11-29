"""Sidechain audit bench for multi-key ducking."""

from .engine import BankResult, ControlCurve, build_frame_powers, process_bank, process_key
from .metrics import MetricLimits, evaluate_control
from .models import BankConfig, KeyConfig, Scenario, SourceRef, Span
from .report import build_report
from .scene import DEFAULT_SCENARIO, Scene, bus_definitions, generate_scene

__all__ = [
    "BankConfig",
    "BankResult",
    "ControlCurve",
    "DEFAULT_SCENARIO",
    "KeyConfig",
    "MetricLimits",
    "Scene",
    "Scenario",
    "SourceRef",
    "Span",
    "build_frame_powers",
    "build_report",
    "bus_definitions",
    "evaluate_control",
    "generate_scene",
    "process_bank",
    "process_key",
]
