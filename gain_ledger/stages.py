"""Gain stages. Each stage produces a per-sample linear gain ledger."""

from __future__ import annotations

import math
from typing import List, Sequence, Tuple


def db_to_linear(db: float) -> float:
    return 10.0 ** (db / 20.0)


def linear_to_db(gain: float) -> float:
    if gain <= 0.0:
        return -math.inf
    return 20.0 * math.log10(gain)


class GainStage:
    """Base class: a named account in the gain ledger."""

    name: str = "stage"

    def gains(self, n_samples: int, sample_rate: float) -> List[float]:
        raise NotImplementedError

    def summary_db(self, n_samples: int, sample_rate: float) -> Tuple[float, float]:
        """(min, max) gain of this stage in dB over the buffer."""
        dbs = [linear_to_db(g) for g in self.gains(n_samples, sample_rate)]
        return min(dbs), max(dbs)


class _ConstantStage(GainStage):
    def __init__(self, db: float) -> None:
        self.db = float(db)
        self._gain = db_to_linear(self.db)

    def gains(self, n_samples: int, sample_rate: float) -> List[float]:
        return [self._gain] * n_samples


class ClipGain(_ConstantStage):
    """Static per-clip gain set by the editor (pre-fader, pre-automation)."""

    name = "clip_gain"


class ChannelFader(_ConstantStage):
    """Mixer channel fader (post-clip, pre-master)."""

    name = "channel_fader"


class MasterTrim(_ConstantStage):
    """Master bus trim, last stage before export."""

    name = "master_trim"


class ClipAutomation(GainStage):
    """Time-varying clip automation.

    Breakpoints are (time_seconds, dB) pairs, interpolated linearly in the
    dB domain. Edge values are held outside the breakpoint range. With no
    breakpoints the stage is unity.
    """

    name = "clip_automation"

    def __init__(self, breakpoints: Sequence[Tuple[float, float]] = ()) -> None:
        pts = sorted((float(t), float(db)) for t, db in breakpoints)
        for i in range(1, len(pts)):
            if pts[i][0] == pts[i - 1][0]:
                raise ValueError("duplicate breakpoint time: %r" % (pts[i][0],))
        self.breakpoints = pts

    def db_at(self, t: float) -> float:
        pts = self.breakpoints
        if not pts:
            return 0.0
        if t <= pts[0][0]:
            return pts[0][1]
        if t >= pts[-1][0]:
            return pts[-1][1]
        for i in range(1, len(pts)):
            t0, db0 = pts[i - 1]
            t1, db1 = pts[i]
            if t0 <= t <= t1:
                frac = (t - t0) / (t1 - t0)
                return db0 + frac * (db1 - db0)
        return pts[-1][1]

    def gains(self, n_samples: int, sample_rate: float) -> List[float]:
        return [db_to_linear(self.db_at(i / sample_rate)) for i in range(n_samples)]
