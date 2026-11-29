"""CLI demo: reproduce the editor/mixer gain-compensation scenario.

Scenario: the editor cut the clip by CLIP_DB, the mixer compensated with
the opposite amount on the channel fader. Net gain is 0 dB, so the ideal
export equals the source. The audit shows whether the serial export path
stays transparent, and what happens when an export applies the stages in
a different order.
"""

from __future__ import annotations

import math
import sys
from typing import List, Sequence

from .ledger import CHAIN_ORDER, AuditReport, GainLedger
from .stages import ChannelFader, ClipAutomation, ClipGain, MasterTrim

SR = 48000.0
DURATION = 0.1  # seconds
CLIP_DB = -6.0
FADER_DB = +6.0
TRIM_DB = -0.5
SOURCE_PEAK = 0.9


def make_source(n: int) -> List[float]:
    """Hot source: 1 kHz tone peaking at SOURCE_PEAK plus a transient."""
    out = [SOURCE_PEAK * math.sin(2.0 * math.pi * 1000.0 * i / SR) for i in range(n)]
    out[n // 4] = 0.98  # transient close to full scale
    return out


def fmt_db(v: float) -> str:
    return "-inf" if v == -math.inf else f"{v:+.2f}"


def print_audit(title: str, report: AuditReport, order: Sequence[str]) -> None:
    print(f"== {title} ==")
    print(f"order: {' -> '.join(order)}")
    print(f"{'stage':<16} {'min dB':>8} {'max dB':>8} {'peak':>7} {'clipped':>8}")
    for st in report.stages:
        print(
            f"{st.name:<16} {fmt_db(st.min_db):>8} {fmt_db(st.max_db):>8} "
            f"{st.node_peak:>7.4f} {st.clipped_samples:>8}"
        )
    print(
        f"total gain: {fmt_db(report.total_min_db)} .. {fmt_db(report.total_max_db)} dB"
    )
    print(f"max |serial-ideal|: {report.max_abs_diff:.3e}")
    print(f"first divergent sample: {report.first_divergent}")
    print(f"clipped samples: {report.total_clipped_samples}")
    print(f"transparent: {report.transparent}")
    print()


def main(argv: Sequence[str]) -> int:
    n = int(SR * DURATION)
    source = make_source(n)
    ledger = GainLedger(
        clip_gain=ClipGain(CLIP_DB),
        clip_automation=ClipAutomation([(0.0, 0.0), (DURATION, -1.5)]),
        channel_fader=ChannelFader(FADER_DB),
        master_trim=MasterTrim(TRIM_DB),
        sample_rate=SR,
    )

    print_audit("canonical order", ledger.audit(source), CHAIN_ORDER)

    bad_order = ("channel_fader", "clip_gain", "clip_automation", "master_trim")
    print_audit("fader-before-clip-gain export", ledger.audit(source, order=bad_order), bad_order)

    # Per-sample spot check of the total gain at three positions.
    totals = ledger.total_gains(n)
    per_stage = ledger.stage_gains(n)
    print("== per-sample total-gain check ==")
    for i in (0, n // 4, n - 1):
        product = 1.0
        for name in CHAIN_ORDER:
            product *= per_stage[name][i]
        ok = abs(product - totals[i]) <= 1e-12 * max(1.0, abs(totals[i]))
        detail = "  ".join(f"{name}={per_stage[name][i]:.6f}" for name in CHAIN_ORDER)
        print(f"sample {i:>5}: total={totals[i]:.6f} product={product:.6f} ok={ok}")
        print(f"          {detail}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
