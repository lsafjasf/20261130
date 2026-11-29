"""Multi-key sidechain detection and control-curve generation."""

from __future__ import annotations

from dataclasses import dataclass, replace
from math import exp, isfinite, log10

from .models import BankConfig, KeyConfig, SourceRef
from .scene import Scene


SILENCE_DBFS = -200.0


@dataclass(frozen=True, slots=True)
class FramePowers:
    control_ms: float
    block_size: int
    powers: dict[str, list[float]]

    @property
    def frame_count(self) -> int:
        return len(next(iter(self.powers.values())))

    @property
    def times_ms(self) -> list[float]:
        return [index * self.control_ms for index in range(self.frame_count)]

    def source_level_dbfs(self, source_id: str, frame: int) -> float:
        return _power_to_dbfs(self.powers[source_id][frame])

    def key_level_dbfs(self, key: KeyConfig, frame: int) -> float:
        power = 0.0
        for ref in key.sources:
            power += self.powers[ref.source_id][frame] * ref.gain * ref.gain
        return _power_to_dbfs(power)


def _power_to_dbfs(power: float) -> float:
    if not isfinite(power) or power <= 0.0:
        return SILENCE_DBFS
    return max(SILENCE_DBFS, 10.0 * log10(power))


def build_frame_powers(scene: Scene, control_ms: float = 1.0) -> FramePowers:
    if not (isfinite(control_ms) and control_ms > 0.0):
        raise ValueError("control_ms must be finite and positive")
    block_size = max(1, int(round(scene.sample_rate * control_ms / 1000.0)))
    frame_count = (scene.frame_count + block_size - 1) // block_size
    powers: dict[str, list[float]] = {
        source_id: [0.0] * frame_count for source_id in scene.sources
    }
    for source_id, samples in scene.sources.items():
        target = powers[source_id]
        for index, value in enumerate(samples):
            target[index // block_size] += value * value
    for target in powers.values():
        for index in range(frame_count):
            target[index] /= block_size
    return FramePowers(
        control_ms=control_ms,
        block_size=block_size,
        powers=powers,
    )


@dataclass(slots=True)
class ControlCurve:
    key_id: str
    preset: str
    times_ms: list[float]
    key_level_dbfs: list[float]
    target_gr_db: list[float]
    smoothed_gr_db: list[float]
    applied_gain: list[float]
    hold_active: list[bool]

    def __len__(self) -> int:
        return len(self.times_ms)


@dataclass(slots=True)
class BankResult:
    bank: BankConfig
    curves: dict[str, ControlCurve]
    times_ms: list[float]
    combined_target_gr_db: list[float]
    combined_gr_db: list[float]
    combined_gain: list[float]

    def __len__(self) -> int:
        return len(self.times_ms)


class _Detector:
    def __init__(self, key: KeyConfig, control_ms: float) -> None:
        self.key = key
        self.control_ms = control_ms
        self.attack = 1.0 - exp(-control_ms / key.attack_ms)
        self.release = 1.0 - exp(-control_ms / key.release_ms)
        self.gr_db = 0.0
        self.hold_left_ms = 0.0

    def _static_reduction(self, level_dbfs: float) -> float:
        threshold = self.key.threshold_dbfs
        knee = self.key.knee_db
        delta = level_dbfs - threshold
        slope = 1.0 - 1.0 / self.key.ratio
        if delta <= -knee / 2.0:
            reduction = 0.0
        elif delta >= knee / 2.0:
            reduction = delta * slope
        else:
            x = delta + knee / 2.0
            reduction = slope * x * x / (2.0 * knee)
        return min(self.key.range_db, max(0.0, reduction))

    def step(self, level_dbfs: float) -> tuple[float, float, bool]:
        target = self._static_reduction(level_dbfs)
        hold_active = False
        if target > self.gr_db:
            self.gr_db += (target - self.gr_db) * self.attack
            self.hold_left_ms = self.key.hold_ms
        elif target < self.gr_db:
            if target <= 1e-12 and self.hold_left_ms > 0.0:
                self.hold_left_ms = max(0.0, self.hold_left_ms - self.control_ms)
                hold_active = True
            else:
                self.gr_db += (target - self.gr_db) * self.release
        if self.gr_db < 1e-12:
            self.gr_db = 0.0
        return target, self.gr_db, hold_active


def process_key(powers: FramePowers, key: KeyConfig) -> ControlCurve:
    detector = _Detector(key, powers.control_ms)
    times: list[float] = []
    levels: list[float] = []
    targets: list[float] = []
    smoothed: list[float] = []
    gains: list[float] = []
    holds: list[bool] = []

    for frame in range(powers.frame_count):
        level = powers.key_level_dbfs(key, frame)
        target, reduction, hold = detector.step(level)
        times.append(frame * powers.control_ms)
        levels.append(level)
        targets.append(target)
        smoothed.append(reduction)
        gains.append(10.0 ** (-reduction / 20.0))
        holds.append(hold)

    return ControlCurve(
        key_id=key.id,
        preset=key.preset,
        times_ms=times,
        key_level_dbfs=levels,
        target_gr_db=targets,
        smoothed_gr_db=smoothed,
        applied_gain=gains,
        hold_active=holds,
    )


def process_bank(powers: FramePowers, bank: BankConfig) -> BankResult:
    curves = {key.id: process_key(powers, key) for key in bank.keys}
    count = powers.frame_count
    combined_target = [0.0] * count
    combined_gr = [0.0] * count
    combined_gain = [1.0] * count
    for curve in curves.values():
        for index in range(count):
            if curve.target_gr_db[index] > combined_target[index]:
                combined_target[index] = curve.target_gr_db[index]
            if curve.smoothed_gr_db[index] > combined_gr[index]:
                combined_gr[index] = curve.smoothed_gr_db[index]
    for index, reduction in enumerate(combined_gr):
        combined_gain[index] = 10.0 ** (-reduction / 20.0)
    return BankResult(
        bank=bank,
        curves=curves,
        times_ms=powers.times_ms,
        combined_target_gr_db=combined_target,
        combined_gr_db=combined_gr,
        combined_gain=combined_gain,
    )


def key_with_settings(
    key: KeyConfig,
    *,
    threshold_dbfs: float | None = None,
    release_ms: float | None = None,
) -> KeyConfig:
    changes: dict[str, float] = {}
    if threshold_dbfs is not None:
        changes["threshold_dbfs"] = threshold_dbfs
    if release_ms is not None:
        changes["release_ms"] = release_ms
    return replace(key, **changes)


def production_bank() -> BankConfig:
    """Build the recommended bank.

    Dedicated dialogue and insert keys respond independently. A quieter
    program fallback catches unexpected material without making the music
    return part of its own detector loop.
    """
    dialogue = KeyConfig(
        id="dialogue",
        sources=(SourceRef("dialogue"),),
        threshold_dbfs=-22.0,
        ratio=4.0,
        attack_ms=5.0,
        hold_ms=45.0,
        release_ms=350.0,
    )
    insert = KeyConfig(
        id="insert",
        sources=(SourceRef("insert"),),
        threshold_dbfs=-24.0,
        ratio=4.0,
        attack_ms=3.0,
        hold_ms=30.0,
        release_ms=400.0,
    )
    fallback = KeyConfig(
        id="program_fallback",
        sources=(
            SourceRef("dialogue"),
            SourceRef("insert"),
            SourceRef("fx", gain=0.5),
        ),
        threshold_dbfs=-15.0,
        ratio=3.0,
        attack_ms=6.0,
        hold_ms=80.0,
        release_ms=900.0,
    )
    return BankConfig(id="production_voice_final", keys=(dialogue, insert, fallback))
