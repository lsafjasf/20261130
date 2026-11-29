"""Verify that comp edit points show no sample-level phase discontinuity.

Compares the largest first-difference inside each crossfade window against the
median first-difference of the whole line. A hard splice produces a spike many
times larger than the median; an equal-power crossfade stays within the normal
range.
"""

from __future__ import annotations

import json
from pathlib import Path

import numpy as np

from comp_tool.audioio import load_wav


def main(plan_path: str, comp_path: str) -> int:
    plan = json.loads(Path(plan_path).read_text(encoding="utf-8"))
    audio, sample_rate = load_wav(comp_path)
    diffs = np.abs(np.diff(audio))
    baseline = float(np.median(diffs[diffs > 0]))

    print(f"median |delta| across line: {baseline:.6f}")
    worst_ratio = 0.0
    for segment in plan["segments"][1:]:
        center = int(round(segment["timeline_start"] * sample_rate))
        window = diffs[center - sample_rate // 200 : center + sample_rate // 200]
        ratio = float(window.max() / baseline)
        worst_ratio = max(worst_ratio, ratio)
        flag = "ok" if ratio < 8.0 else "SPIKE"
        print(
            f"edit before {segment['id']:>3} ({segment['take']}): "
            f"max|delta|/median = {ratio:6.2f}  {flag}"
        )

    print(f"worst boundary ratio: {worst_ratio:.2f} (threshold 8.0)")
    return 0 if worst_ratio < 8.0 else 1


if __name__ == "__main__":
    raise SystemExit(main("demo/comp/line01.plan.json", "demo/comp/line01.comp.wav"))
