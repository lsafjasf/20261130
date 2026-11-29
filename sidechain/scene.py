"""Deterministic program-material generator used by the audit bench."""

from __future__ import annotations

from array import array
from dataclasses import dataclass
from math import log10, pi, sin

from .models import KeyConfig, Scenario, SourceRef, Span


DEFAULT_SCENARIO = Scenario(
    dialogue_spans=(
        Span(1.0, 4.1),
        Span(7.0, 10.2),
        Span(13.0, 16.4),
        Span(18.0, 19.6),
    ),
    insert_spans=(
        Span(5.0, 6.6),
        Span(11.0, 12.3),
    ),
    fx_spans=(
        Span(0.4, 2.2),
        Span(8.4, 9.8),
        Span(14.2, 15.8),
    ),
)


@dataclass(frozen=True, slots=True)
class Scene:
    sample_rate: int
    duration_s: float
    scenario: Scenario
    sources: dict[str, array]

    @property
    def frame_count(self) -> int:
        return len(self.sources["music"])

    @property
    def duration(self) -> float:
        return self.frame_count / self.sample_rate


def _gate(t: float, rate_hz: float, floor: float = 0.30) -> float:
    """A smooth syllable-rate gate with no hard onsets."""
    return floor + (1.0 - floor) * (0.5 + 0.5 * sin(2.0 * pi * rate_hz * t))


def _dialog_sample(t: float) -> float:
    phase = 2.0 * pi * t
    voice = (
        sin(phase * 157.0)
        + 0.48 * sin(phase * 233.0 + 0.7)
        + 0.22 * sin(phase * 371.0 + 1.1)
    ) / 1.42
    return 0.55 * _gate(t, 3.15) * voice


def _insert_sample(t: float) -> float:
    phase = 2.0 * pi * t
    voice = (
        sin(phase * 219.0)
        + 0.42 * sin(phase * 331.0 + 0.4)
        + 0.20 * sin(phase * 557.0 + 0.9)
    ) / 1.38
    return 0.67 * _gate(t, 4.05, floor=0.38) * voice


def _fx_sample(t: float) -> float:
    phase = 2.0 * pi * t
    bed = sin(phase * 71.0) + 0.5 * sin(phase * 113.0 + 0.3)
    return 0.014 * bed * (0.6 + 0.4 * sin(phase * 0.17))


def _music_sample(t: float) -> float:
    phase = 2.0 * pi * t
    bed = (
        sin(phase * 110.0)
        + 0.55 * sin(phase * 220.0 + 0.2)
        + 0.20 * sin(phase * 330.0 + 1.0)
    ) / 1.45
    tremolo = 0.68 + 0.32 * (0.5 + 0.5 * sin(phase * 4.25))
    return 0.082 * tremolo * bed


def generate_scene(
    *,
    sample_rate: int = 48_000,
    duration_s: float = 20.0,
    scenario: Scenario = DEFAULT_SCENARIO,
) -> Scene:
    if sample_rate < 1_000:
        raise ValueError("sample_rate must be >= 1000")
    if duration_s <= 0.0:
        raise ValueError("duration_s must be positive")
    for span in scenario.active_spans():
        if span.end_s > duration_s:
            raise ValueError(
                f"scenario span {span.start_s:g}-{span.end_s:g}s "
                f"exceeds duration {duration_s:g}s"
            )

    n = int(round(sample_rate * duration_s))
    dialogue = array("f", [0.0]) * n
    insert = array("f", [0.0]) * n
    fx = array("f", [0.0]) * n
    music = array("f", [0.0]) * n

    for index in range(n):
        t = index / sample_rate
        if scenario.is_dialogue(t):
            dialogue[index] = _dialog_sample(t)
        if scenario.is_insert(t):
            insert[index] = _insert_sample(t)
        if scenario.is_fx(t):
            fx[index] = _fx_sample(t)
        music[index] = _music_sample(t)

    return Scene(
        sample_rate=sample_rate,
        duration_s=duration_s,
        scenario=scenario,
        sources={
            "dialogue": dialogue,
            "insert": insert,
            "fx": fx,
            "music": music,
        },
    )


def source_dbfs(scene: Scene, source_id: str, active_only: bool = True) -> float:
    samples = scene.sources[source_id]
    total = 0.0
    count = 0
    for value in samples:
        if active_only and value == 0.0:
            continue
        total += value * value
        count += 1
    if count == 0 or total == 0.0:
        return -200.0
    return 10.0 * log10(total / count)


def bus_definitions() -> dict[str, KeyConfig]:
    """Single-key buses used for the isolation scan.

    Music is deliberately not a key source: using a program bus that contains
    the music it controls creates a feedback path and invites 4 Hz pumping.
    """
    return {
        "dialog_premix": KeyConfig(
            id="dialog_premix",
            sources=(SourceRef("dialogue"),),
            threshold_dbfs=-24.0,
        ),
        "insert_only": KeyConfig(
            id="insert_only",
            sources=(SourceRef("insert"),),
            threshold_dbfs=-24.0,
        ),
        "dialog_plus_insert": KeyConfig(
            id="dialog_plus_insert",
            sources=(SourceRef("dialogue"), SourceRef("insert")),
            threshold_dbfs=-24.0,
        ),
        "final_output": KeyConfig(
            id="final_output",
            sources=(
                SourceRef("dialogue"),
                SourceRef("insert"),
                SourceRef("fx", gain=0.5),
                SourceRef("music"),
            ),
            threshold_dbfs=-24.0,
        ),
    }
