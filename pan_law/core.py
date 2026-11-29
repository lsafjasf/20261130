from __future__ import annotations

import math
from dataclasses import dataclass
from typing import Literal


LawName = Literal["constant_power", "linear", "logarithmic"]
LAW_NAMES: tuple[LawName, ...] = (
    "constant_power",
    "linear",
    "logarithmic",
)

EQUAL_POWER_CENTER_ATTENUATION_DB = 20.0 * math.log10(1.0 / math.sqrt(2.0))
DEFAULT_HARD_EDGE_ATTENUATION_DB = -96.0


@dataclass(frozen=True)
class PanGain:
    left: float
    right: float

    @property
    def amplitude_sum(self) -> float:
        return self.left + self.right

    @property
    def power_sum(self) -> float:
        return self.left * self.left + self.right * self.right

    @property
    def amplitude_sum_db(self) -> float:
        return to_db(self.amplitude_sum)

    @property
    def power_sum_db(self) -> float:
        return to_db(self.power_sum)


def to_db(value: float) -> float:
    if value <= 0.0:
        return float("-inf")
    return 20.0 * math.log10(value)


def clamp_pan(pan: float) -> float:
    return min(1.0, max(-1.0, pan))


def constant_power_gains(pan: float) -> PanGain:
    position = (clamp_pan(pan) + 1.0) * 0.5
    angle = position * math.pi * 0.5
    return PanGain(math.cos(angle), math.sin(angle))


def linear_gains(pan: float) -> PanGain:
    right = (clamp_pan(pan) + 1.0) * 0.5
    return PanGain(1.0 - right, right)


def logarithmic_gains(
    pan: float,
    center_attenuation_db: float = EQUAL_POWER_CENTER_ATTENUATION_DB,
    hard_edge_attenuation_db: float = DEFAULT_HARD_EDGE_ATTENUATION_DB,
) -> PanGain:
    position = (clamp_pan(pan) + 1.0) * 0.5
    left_distance = position
    right_distance = 1.0 - position
    return PanGain(
        _log_channel_gain(
            left_distance,
            center_attenuation_db,
            hard_edge_attenuation_db,
        ),
        _log_channel_gain(
            right_distance,
            center_attenuation_db,
            hard_edge_attenuation_db,
        ),
    )


def _log_channel_gain(
    distance_from_own_edge: float,
    center_attenuation_db: float,
    hard_edge_attenuation_db: float,
) -> float:
    if distance_from_own_edge >= 1.0:
        return 0.0
    if distance_from_own_edge <= 0.5:
        attenuation_db = (
            2.0 * distance_from_own_edge * center_attenuation_db
        )
    else:
        attenuation_db = center_attenuation_db + 2.0 * (
            distance_from_own_edge - 0.5
        ) * (hard_edge_attenuation_db - center_attenuation_db)
    return 10.0 ** (attenuation_db / 20.0)


def gains_for_law(
    law: LawName,
    pan: float,
    log_center_attenuation_db: float = EQUAL_POWER_CENTER_ATTENUATION_DB,
    log_hard_edge_attenuation_db: float = DEFAULT_HARD_EDGE_ATTENUATION_DB,
) -> PanGain:
    if law == "constant_power":
        return constant_power_gains(pan)
    if law == "linear":
        return linear_gains(pan)
    if law == "logarithmic":
        return logarithmic_gains(
            pan,
            log_center_attenuation_db,
            log_hard_edge_attenuation_db,
        )
    raise ValueError(f"unknown pan law: {law!r}")


def _smoothstep(value: float) -> float:
    return value * value * (3.0 - 2.0 * value)


def _interpolate_gains(start: PanGain, end: PanGain, amount: float) -> PanGain:
    start_radius = math.hypot(start.left, start.right)
    end_radius = math.hypot(end.left, end.right)
    start_direction = PanGain(
        start.left / start_radius,
        start.right / start_radius,
    )
    end_direction = PanGain(
        end.left / end_radius,
        end.right / end_radius,
    )
    direction = PanGain(
        (1.0 - amount) * start_direction.left
        + amount * end_direction.left,
        (1.0 - amount) * start_direction.right
        + amount * end_direction.right,
    )
    direction_radius = math.hypot(direction.left, direction.right)
    radius = (1.0 - amount) * start_radius + amount * end_radius
    return PanGain(
        radius * direction.left / direction_radius,
        radius * direction.right / direction_radius,
    )


class SmoothPanLaw:
    def __init__(
        self,
        law: LawName = "constant_power",
        sample_rate: float = 48000.0,
        transition_seconds: float = 0.02,
        log_center_attenuation_db: float = EQUAL_POWER_CENTER_ATTENUATION_DB,
        log_hard_edge_attenuation_db: float = DEFAULT_HARD_EDGE_ATTENUATION_DB,
    ) -> None:
        if sample_rate <= 0.0:
            raise ValueError("sample_rate must be positive")
        if transition_seconds < 0.0:
            raise ValueError("transition_seconds cannot be negative")
        if law not in LAW_NAMES:
            raise ValueError(f"unknown pan law: {law!r}")
        self.law = law
        self.sample_rate = sample_rate
        self.transition_seconds = transition_seconds
        self.log_center_attenuation_db = log_center_attenuation_db
        self.log_hard_edge_attenuation_db = log_hard_edge_attenuation_db
        self._frames_total = round(sample_rate * transition_seconds)
        self._frames_remaining = 0
        self._transition_start = PanGain(0.0, 0.0)
        self._output = gains_for_law(law, 0.0)

    def process(self, pan: float, law: LawName | None = None) -> PanGain:
        target = gains_for_law(
            law or self.law,
            pan,
            self.log_center_attenuation_db,
            self.log_hard_edge_attenuation_db,
        )
        if law is not None and law != self.law:
            self._transition_start = self._output
            self.law = law
            self._frames_remaining = max(1, self._frames_total)

        if self._frames_remaining == 0:
            self._output = target
            return target

        total_frames = max(1, self._frames_total)
        frame_index = total_frames - self._frames_remaining + 1
        progress = frame_index / total_frames
        amount = _smoothstep(min(1.0, progress))
        output = _interpolate_gains(self._transition_start, target, amount)
        self._frames_remaining -= 1
        if self._frames_remaining == 0:
            output = target
        self._output = output
        return output


def trajectory(
    law: LawName,
    steps: int = 21,
    log_center_attenuation_db: float = EQUAL_POWER_CENTER_ATTENUATION_DB,
    log_hard_edge_attenuation_db: float = DEFAULT_HARD_EDGE_ATTENUATION_DB,
) -> list[dict[str, float | str]]:
    if steps < 2:
        raise ValueError("steps must be at least 2")
    rows: list[dict[str, float | str]] = []
    for index in range(steps):
        pan = -1.0 + 2.0 * index / (steps - 1)
        gains = gains_for_law(
            law,
            pan,
            log_center_attenuation_db,
            log_hard_edge_attenuation_db,
        )
        rows.append(
            {
                "law": law,
                "pan": pan,
                "left": gains.left,
                "right": gains.right,
                "amplitude_sum": gains.amplitude_sum,
                "power_sum": gains.power_sum,
                "amplitude_sum_db": gains.amplitude_sum_db,
                "power_sum_db": gains.power_sum_db,
            }
        )
    return rows
