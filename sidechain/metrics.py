"""Objective checks for insert misses, speech over-ducking, and pumping."""

from __future__ import annotations

from dataclasses import dataclass
from math import cos, pi, sin, sqrt

from .models import Span
from .scene import Scene


@dataclass(frozen=True, slots=True)
class MetricLimits:
    speech_min_duck_db: float = 1.0
    speech_min_coverage: float = 0.90
    mean_duck_limit_db: float = 12.0
    deep_duck_db: float = 12.0
    deep_duck_limit_ratio: float = 0.25
    required_insert_duck_db: float = 2.0
    max_insert_latency_ms: float = 120.0
    insert_tail_ms: float = 200.0
    min_insert_tail_coverage: float = 0.90
    pumping_score_limit: float = 0.45
    pumping_min_depth_db: float = 0.35


def _percentile(values: list[float], fraction: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    position = (len(ordered) - 1) * fraction
    low = int(position)
    high = min(low + 1, len(ordered) - 1)
    weight = position - low
    return ordered[low] * (1.0 - weight) + ordered[high] * weight


def _mean(values: list[float]) -> float:
    return sum(values) / len(values) if values else 0.0


def _frame_centers(control_ms: float, count: int) -> list[float]:
    half = control_ms / 2000.0
    return [index * control_ms / 1000.0 + half for index in range(count)]


def _active_indices(
    times_s: list[float], spans: tuple[Span, ...]
) -> list[int]:
    result: list[int] = []
    for index, t in enumerate(times_s):
        if any(span.contains(t) for span in spans):
            result.append(index)
    return result


def _pumping_scan(
    control_ms: float,
    gr_db: list[float],
    active: list[bool],
    limits: MetricLimits,
) -> tuple[float, float | None]:
    runs: list[list[float]] = []
    current: list[float] = []
    min_run_frames = max(50, int(round(1200.0 / control_ms)))
    for index, is_music in enumerate(active):
        if is_music:
            current.append(gr_db[index])
        elif current:
            if len(current) >= min_run_frames:
                runs.append(current)
            current = []
    if len(current) >= min_run_frames:
        runs.append(current)

    best_score = 0.0
    best_rate: float | None = None
    for run in runs:
        depth = _percentile(run, 0.95) - _percentile(run, 0.05)
        if depth < limits.pumping_min_depth_db:
            continue
        radius = max(10, int(round(125.0 / control_ms)))
        if len(run) <= 2 * radius + 200:
            continue
        trend: list[float] = []
        for index in range(len(run)):
            low = max(0, index - radius)
            high = min(len(run), index + radius + 1)
            trend.append(sum(run[low:high]) / (high - low))
        detrended = [
            run[index] - trend[index]
            for index in range(radius, len(run) - radius)
        ]
        n = len(detrended)
        mean = _mean(detrended)
        detrended = [value - mean for value in detrended]
        power = sum(value * value for value in detrended) / n
        if power <= 1e-12:
            continue
        window = [0.5 - 0.5 * cos(2.0 * pi * i / (n - 1)) for i in range(n)]
        window_sum = sum(window)
        peak_power = 0.0
        peak_rate = 0.0
        for step in range(20, 61):
            rate = step / 10.0
            omega = 2.0 * pi * rate / 1000.0
            real = 0.0
            imag = 0.0
            for i, value in enumerate(detrended):
                angle = omega * i
                weighted = value * window[i]
                real += weighted * cos(angle)
                imag -= weighted * sin(angle)
            amplitude = 2.0 * sqrt(real * real + imag * imag) / window_sum
            amplitude_power = 0.5 * amplitude * amplitude
            if amplitude_power > peak_power:
                peak_power = amplitude_power
                peak_rate = rate
        tonality = min(1.0, peak_power / power)
        depth_factor = min(1.0, max(0.0, (depth - 0.10) / 1.20))
        score = tonality * depth_factor
        if score > best_score:
            best_score = score
            best_rate = peak_rate
    return round(best_score, 4), (round(best_rate, 2) if best_rate else None)


def evaluate_control(
    scene: Scene,
    *,
    bus: str,
    preset: str,
    times_ms: list[float],
    target_gr_db: list[float],
    smoothed_gr_db: list[float],
    limits: MetricLimits = MetricLimits(),
) -> dict[str, object]:
    control_ms = times_ms[1] - times_ms[0] if len(times_ms) > 1 else 1.0
    times_s = _frame_centers(control_ms, len(times_ms))

    dialogue_idx = _active_indices(times_s, scene.scenario.dialogue_spans)
    insert_idx = _active_indices(times_s, scene.scenario.insert_spans)
    insert_set = set(insert_idx)
    dialogue_set = set(dialogue_idx)
    music_only = [
        index not in insert_set and index not in dialogue_set
        for index in range(len(times_ms))
    ]

    speech_gr = [smoothed_gr_db[index] for index in dialogue_idx]
    speech_coverage = (
        sum(value >= limits.speech_min_duck_db for value in speech_gr) / len(speech_gr)
        if speech_gr
        else 0.0
    )
    mean_speech_gr = _mean(speech_gr)
    deep_ratio = (
        sum(value >= limits.deep_duck_db for value in speech_gr) / len(speech_gr)
        if speech_gr
        else 0.0
    )

    insert_latencies: list[float | None] = []
    tail_fractions: list[float] = []
    for span in scene.scenario.insert_spans:
        indices = [
            index
            for index, t in enumerate(times_s)
            if span.start_s <= t < span.end_s
        ]
        if not indices:
            continue
        start_index = indices[0]
        hit = next(
            (
                index
                for index in indices
                if smoothed_gr_db[index] >= limits.required_insert_duck_db
            ),
            None,
        )
        insert_latencies.append(
            None
            if hit is None
            else (hit - start_index) * control_ms
        )
        tail = [
            index
            for index in indices
            if times_s[index] >= span.start_s + limits.insert_tail_ms / 1000.0
        ]
        if tail:
            tail_fractions.append(
                sum(
                    smoothed_gr_db[index] >= limits.required_insert_duck_db
                    for index in tail
                )
                / len(tail)
            )

    valid_latencies = [value for value in insert_latencies if value is not None]
    worst_latency = (
        max(valid_latencies)
        if valid_latencies and len(valid_latencies) == len(insert_latencies)
        else None
    )
    tail_coverage = _mean(tail_fractions)
    pumping_score, pumping_rate = _pumping_scan(
        control_ms,
        smoothed_gr_db,
        music_only,
        limits,
    )

    defects: list[str] = []
    if speech_coverage < limits.speech_min_coverage:
        defects.append("speech_under_ducked")
    if (
        mean_speech_gr > limits.mean_duck_limit_db
        or deep_ratio > limits.deep_duck_limit_ratio
    ):
        defects.append("speech_crushed_over_duck")
    if (
        tail_coverage < limits.min_insert_tail_coverage
        or worst_latency is None
        or worst_latency > limits.max_insert_latency_ms
    ):
        defects.append("insert_not_ducked")
    if pumping_score >= limits.pumping_score_limit:
        defects.append("music_pumping")

    return {
        "bus": bus,
        "preset": preset,
        "speech_coverage": round(speech_coverage, 4),
        "mean_gr_speech_db": round(mean_speech_gr, 2),
        "max_gr_db": round(max(smoothed_gr_db, default=0.0), 2),
        "deep_duck_ratio": round(deep_ratio, 4),
        "insert_latency_ms": (
            round(worst_latency, 1) if worst_latency is not None else None
        ),
        "insert_tail_coverage": round(tail_coverage, 4),
        "pumping_score": pumping_score,
        "pumping_rate_hz": pumping_rate,
        "defects": ";".join(defects),
    }
