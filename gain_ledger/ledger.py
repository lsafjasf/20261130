"""Gain ledger: combines the four stages and audits them per sample.

Two render paths are provided. ``render_ideal`` multiplies all stage gains
into a single per-sample total and applies it once; it is the mathematical
reference and is order-independent. ``render_serial`` applies each stage in
chain order, hard-clipping the signal to the headroom after every stage; it
models export paths with limited inter-stage headroom (fixed point, clipped
inserts) and is where order-dependent distortion shows up: a clip-gain cut
compensated later on the fader is only lossless if no intermediate node
clips.
"""

from __future__ import annotations

from dataclasses import dataclass
from typing import Dict, List, Sequence, Tuple

from .stages import (
    ChannelFader,
    ClipAutomation,
    ClipGain,
    GainStage,
    MasterTrim,
    linear_to_db,
)

CHAIN_ORDER = ("clip_gain", "clip_automation", "channel_fader", "master_trim")


@dataclass
class StageReport:
    """Ledger entry for one stage over one rendered buffer."""

    name: str
    min_db: float
    max_db: float
    node_peak: float
    clipped_samples: int = 0
    first_clip: int = -1


@dataclass
class AuditReport:
    n_samples: int
    headroom: float
    stages: List[StageReport]
    total_min_db: float
    total_max_db: float
    max_abs_diff: float
    first_divergent: int
    total_clipped_samples: int

    @property
    def transparent(self) -> bool:
        """True when the serial path matches the ideal path sample-exact."""
        return self.total_clipped_samples == 0 and self.max_abs_diff <= 1e-9


class GainLedger:
    """Owns the four gain accounts and renders/audits buffers."""

    def __init__(
        self,
        clip_gain: ClipGain | None = None,
        clip_automation: ClipAutomation | None = None,
        channel_fader: ChannelFader | None = None,
        master_trim: MasterTrim | None = None,
        sample_rate: float = 48000.0,
    ) -> None:
        self.sample_rate = float(sample_rate)
        self.stages: Tuple[GainStage, ...] = (
            clip_gain or ClipGain(0.0),
            clip_automation or ClipAutomation(),
            channel_fader or ChannelFader(0.0),
            master_trim or MasterTrim(0.0),
        )
        names = tuple(s.name for s in self.stages)
        if names != CHAIN_ORDER:
            raise ValueError("stages out of order: %r" % (names,))

    def stage_gains(self, n_samples: int) -> Dict[str, List[float]]:
        return {s.name: s.gains(n_samples, self.sample_rate) for s in self.stages}

    def total_gains(self, n_samples: int) -> List[float]:
        """Per-sample total linear gain: product of the four accounts."""
        per_stage = self.stage_gains(n_samples)
        total = [1.0] * n_samples
        for name in CHAIN_ORDER:
            gs = per_stage[name]
            for i in range(n_samples):
                total[i] *= gs[i]
        return total

    def render_ideal(self, samples: Sequence[float]) -> List[float]:
        total = self.total_gains(len(samples))
        return [x * g for x, g in zip(samples, total)]

    def render_serial(
        self,
        samples: Sequence[float],
        headroom: float = 1.0,
        order: Sequence[str] = CHAIN_ORDER,
    ) -> Tuple[List[float], List[StageReport]]:
        """Apply stages in ``order``, clipping to +/-headroom after each one.

        ``order`` defaults to the canonical chain order; passing a different
        permutation models an export path whose processing order differs
        from the ledger's.
        """
        if sorted(order) != sorted(CHAIN_ORDER):
            raise ValueError("order must be a permutation of %r" % (CHAIN_ORDER,))
        by_name = {s.name: s for s in self.stages}
        n = len(samples)
        buf = list(samples)
        reports: List[StageReport] = []
        for name in order:
            stage = by_name[name]
            gs = stage.gains(n, self.sample_rate)
            clipped = 0
            first_clip = -1
            peak = 0.0
            for i in range(n):
                raw = buf[i] * gs[i]
                y = min(headroom, max(-headroom, raw))
                if abs(raw) > headroom:
                    clipped += 1
                    if first_clip < 0:
                        first_clip = i
                buf[i] = y
                if abs(y) > peak:
                    peak = abs(y)
            lo, hi = stage.summary_db(n, self.sample_rate)
            reports.append(StageReport(stage.name, lo, hi, peak, clipped, first_clip))
        return buf, reports

    def audit(
        self,
        samples: Sequence[float],
        headroom: float = 1.0,
        order: Sequence[str] = CHAIN_ORDER,
    ) -> AuditReport:
        """Per-sample reconciliation of serial vs ideal render."""
        n = len(samples)
        ideal = self.render_ideal(samples)
        serial, reports = self.render_serial(samples, headroom, order)
        max_diff = 0.0
        first_div = -1
        for i in range(n):
            d = abs(serial[i] - ideal[i])
            if d > max_diff:
                max_diff = d
            if d > 1e-9 and first_div < 0:
                first_div = i
        total = self.total_gains(n)
        dbs = [linear_to_db(g) for g in total]
        return AuditReport(
            n_samples=n,
            headroom=headroom,
            stages=reports,
            total_min_db=min(dbs) if dbs else 0.0,
            total_max_db=max(dbs) if dbs else 0.0,
            max_abs_diff=max_diff,
            first_divergent=first_div,
            total_clipped_samples=sum(r.clipped_samples for r in reports),
        )
