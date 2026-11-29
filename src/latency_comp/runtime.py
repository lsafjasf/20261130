"""Block-free runtime compensation with synchronized, click-free migration."""

from __future__ import annotations

import math
from collections.abc import Mapping

from .errors import (
    DelayRangeError,
    FrameFormatError,
    InvalidLatencyError,
)
from .model import CompensationMap
from .reconstruction import compensation_delays


class _DelayLine:
    """A ring buffer supporting integer or fractional delay reads."""

    def __init__(self, max_delay_samples: float) -> None:
        if not math.isfinite(max_delay_samples) or max_delay_samples < 0:
            raise InvalidLatencyError("max delay must be finite and non-negative")
        self.capacity = max(2, math.ceil(max_delay_samples) + 2)
        self.buffer = [0.0] * self.capacity
        self.write_index = 0

    def write(self, value: float) -> None:
        self.buffer[self.write_index] = value

    def read(self, delay_samples: float) -> float:
        if delay_samples < 0:
            raise DelayRangeError("delay cannot be negative")
        if delay_samples > self.capacity - 2:
            raise DelayRangeError(
                f"delay {delay_samples:g} exceeds delay-line capacity {self.capacity - 2}"
            )
        position = self.write_index - delay_samples
        lower = math.floor(position)
        fraction = position - lower
        first = self.buffer[lower % self.capacity]
        second = self.buffer[(lower + 1) % self.capacity]
        return first + fraction * (second - first)

    def advance(self) -> None:
        self.write_index = (self.write_index + 1) % self.capacity


def _smoothstep(value: float) -> float:
    clipped = min(1.0, max(0.0, value))
    return clipped * clipped * (3.0 - 2.0 * clipped)


def _validate_delays(chains: tuple[str, ...], delays: Mapping[str, float]) -> dict[str, float]:
    if set(delays) != set(chains):
        missing = sorted(set(chains) - set(delays))
        extra = sorted(set(delays) - set(chains))
        raise FrameFormatError(
            f"delay map chain mismatch (missing={missing}, extra={extra})"
        )
    result: dict[str, float] = {}
    for name in chains:
        value = float(delays[name])
        if not math.isfinite(value) or value < 0:
            raise InvalidLatencyError(f"delay for {name!r} must be finite and non-negative")
        result[name] = value
    return result


class SmoothCompensator:
    """Delay all chains between complete maps using one shared crossfade.

    A retarget requested during a transition is coalesced into one pending map
    and starts only after the current transition completes. This avoids
    restarting a partially mixed crossfade at a discontinuous point.
    """

    def __init__(
        self,
        chains: tuple[str, ...] | list[str],
        sample_rate: float,
        initial_delays: Mapping[str, float],
        *,
        max_delay_samples: float | None = None,
        transition_seconds: float = 0.02,
    ) -> None:
        self.chains = tuple(chains)
        if not self.chains or len(set(self.chains)) != len(self.chains):
            raise InvalidLatencyError("chains must be non-empty and unique")
        if not math.isfinite(sample_rate) or sample_rate <= 0:
            raise InvalidLatencyError("sample_rate must be positive")
        self.sample_rate = float(sample_rate)
        self._validate_transition(transition_seconds)
        self.transition_seconds = float(transition_seconds)

        self._old_delays = _validate_delays(self.chains, initial_delays)
        self._new_delays = dict(self._old_delays)
        self._pending_delays: dict[str, float] | None = None
        self._pending_transition_seconds: float | None = None
        self._progress = 1.0
        self._step = 0.0

        highest = max(self._old_delays.values(), default=0.0)
        if max_delay_samples is not None:
            if not math.isfinite(max_delay_samples) or max_delay_samples < highest:
                raise DelayRangeError("max_delay_samples is smaller than the initial delays")
            highest = max(highest, float(max_delay_samples))
        self.max_delay_samples = highest
        self._lines = {
            name: _DelayLine(self.max_delay_samples)
            for name in self.chains
        }

    def _validate_transition(self, seconds: float) -> None:
        if not math.isfinite(seconds) or seconds < 0:
            raise InvalidLatencyError("transition_seconds must be finite and non-negative")

    def _begin_transition(self, delays: dict[str, float], seconds: float) -> None:
        self._validate_transition(seconds)
        self._pending_delays = None
        self._pending_transition_seconds = None
        if delays == self._old_delays:
            return
        self._new_delays = delays
        self.transition_seconds = float(seconds)
        transition_samples = round(seconds * self.sample_rate)
        if transition_samples <= 0:
            self._old_delays = dict(delays)
            self._new_delays = dict(delays)
            self._progress = 1.0
            self._step = 0.0
        else:
            self._progress = 0.0
            self._step = 1.0 / transition_samples

    def configure(
        self,
        delays: Mapping[str, float],
        *,
        transition_seconds: float | None = None,
    ) -> None:
        """Request a new complete delay map at a runtime automation boundary."""
        target = _validate_delays(self.chains, delays)
        seconds = (
            self.transition_seconds
            if transition_seconds is None
            else float(transition_seconds)
        )
        self._validate_transition(seconds)
        if max(target.values(), default=0.0) > self.max_delay_samples:
            raise DelayRangeError(
                "requested delays exceed the allocated delay-line capacity"
            )

        if not self.is_migrating:
            self._begin_transition(target, seconds)
            return
        if target == self._new_delays:
            self._pending_delays = None
            self._pending_transition_seconds = None
            return
        self._pending_delays = target
        self._pending_transition_seconds = seconds

    def configure_latencies(
        self,
        latencies: Mapping[str, float],
        *,
        transition_seconds: float | None = None,
    ) -> None:
        """Align complete chain latencies at once, preserving bus phase."""
        if set(latencies) != set(self.chains):
            missing = sorted(set(self.chains) - set(latencies))
            extra = sorted(set(latencies) - set(self.chains))
            raise FrameFormatError(
                f"latency map chain mismatch (missing={missing}, extra={extra})"
            )
        _, delays = compensation_delays(latencies)
        self.configure(delays, transition_seconds=transition_seconds)

    @property
    def is_migrating(self) -> bool:
        return self._progress < 1.0

    @property
    def has_pending(self) -> bool:
        return self._pending_delays is not None

    @property
    def current_delays(self) -> dict[str, float]:
        weight = _smoothstep(self._progress)
        return {
            name: self._old_delays[name]
            + weight * (self._new_delays[name] - self._old_delays[name])
            for name in self.chains
        }

    def process(self, frame: Mapping[str, float]) -> dict[str, float]:
        """Consume one frame with one sample for every mapped chain."""
        if set(frame) != set(self.chains):
            missing = sorted(set(self.chains) - set(frame))
            extra = sorted(set(frame) - set(self.chains))
            raise FrameFormatError(
                f"frame chain mismatch (missing={missing}, extra={extra})"
            )
        for name in self.chains:
            sample = float(frame[name])
            if not math.isfinite(sample):
                raise FrameFormatError(f"frame sample for {name!r} is not finite")
            self._lines[name].write(sample)

        weight = _smoothstep(self._progress)
        output: dict[str, float] = {}
        for name in self.chains:
            line = self._lines[name]
            old = line.read(self._old_delays[name])
            new = line.read(self._new_delays[name])
            output[name] = old + weight * (new - old)
            line.advance()

        if self._progress < 1.0:
            self._progress = min(1.0, self._progress + self._step)
            if self._progress >= 1.0:
                self._old_delays = dict(self._new_delays)
                if self._pending_delays is not None:
                    pending = self._pending_delays
                    seconds = self._pending_transition_seconds or 0.0
                    self._begin_transition(pending, seconds)
        return output


class AutomationCompensator:
    """Apply a compensation map's stages at their exact automation samples."""

    def __init__(
        self,
        compensation_map: CompensationMap,
        *,
        max_delay_samples: float | None = None,
    ) -> None:
        self.map = compensation_map
        first = compensation_map.stages[0]
        allocated_max = compensation_map.max_delay_samples
        if max_delay_samples is not None:
            allocated_max = max(allocated_max, float(max_delay_samples))
        self._engine = SmoothCompensator(
            compensation_map.chains,
            compensation_map.sample_rate,
            first.delays,
            max_delay_samples=allocated_max,
            transition_seconds=0.0,
        )
        self._schedule = [
            (
                math.ceil(stage.at_seconds * compensation_map.sample_rate - 1e-9),
                stage,
            )
            for stage in compensation_map.stages[1:]
        ]
        self._next_stage = 0
        self._sample_position = 0

    @property
    def sample_position(self) -> int:
        return self._sample_position

    @property
    def is_migrating(self) -> bool:
        return self._engine.is_migrating or self._engine.has_pending

    @property
    def current_delays(self) -> dict[str, float]:
        return self._engine.current_delays

    def process(self, frame: Mapping[str, float]) -> dict[str, float]:
        while (
            self._next_stage < len(self._schedule)
            and self._schedule[self._next_stage][0] <= self._sample_position
        ):
            _, stage = self._schedule[self._next_stage]
            self._engine.configure(
                stage.delays,
                transition_seconds=stage.transition_seconds,
            )
            self._next_stage += 1
        output = self._engine.process(frame)
        self._sample_position += 1
        return output

