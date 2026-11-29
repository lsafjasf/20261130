#!/usr/bin/env python3
"""Build a synthetic multitrack session reproducing the reported defect:
one stem (bass) is bounced with a one-sample offset at a cut point, so the
stem resynthesis and the master mix disagree starting exactly at the cut.

Creates session/{kick,bass,pad,hats}.wav, session/mix.wav,
session/cuts.json, session/session.json and session/fixture_truth.json.
"""

import json
import math
import os
import random

from stemalign import write_wav

SR = 48000
LEN = 24000
CUTS = [8000, 16000]
BUG_STEM = "bass"
BUG_REGION = (16000, 24000)
BUG_LAG = 1  # stem content sits one sample LATE versus the mix

F32 = {"tag": 3, "bits": 32, "nch": 1}


def gen_kick(n):
    out = [0.0] * n
    for start in range(0, n, 6000):
        for i in range(1200):
            if start + i >= n:
                break
            t = i / SR
            out[start + i] += 0.9 * math.sin(2 * math.pi * 55 * t) \
                * math.exp(-t * 18)
    return out


def gen_bass(n):
    out = [0.0] * n
    for i in range(n):
        t = i / SR
        env = 0.6 + 0.4 * math.sin(2 * math.pi * 2 * t)
        out[i] = env * (0.50 * math.sin(2 * math.pi * 55 * t)
                        + 0.25 * math.sin(2 * math.pi * 110 * t)
                        + 0.12 * math.sin(2 * math.pi * 220 * t)
                        + 0.06 * math.sin(2 * math.pi * 880 * t)
                        + 0.03 * math.sin(2 * math.pi * 1760 * t))
    return out


def gen_pad(n):
    out = [0.0] * n
    for i in range(n):
        t = i / SR
        trem = 0.7 + 0.3 * math.sin(2 * math.pi * 0.5 * t)
        out[i] = trem * (0.20 * math.sin(2 * math.pi * 220 * t)
                         + 0.15 * math.sin(2 * math.pi * 330 * t)
                         + 0.10 * math.sin(2 * math.pi * 440 * t))
    return out


def gen_hats(n):
    rng = random.Random(42)
    out = [0.0] * n
    for start in range(750, n, 1500):
        for i in range(120):
            if start + i >= n:
                break
            out[start + i] += 0.15 * (rng.random() * 2 - 1) \
                * math.exp(-i / 30)
    return out


def main():
    outdir = os.path.join(os.path.dirname(os.path.abspath(__file__)),
                          "session")
    os.makedirs(outdir, exist_ok=True)
    stems = {"kick": gen_kick(LEN), "bass": gen_bass(LEN),
             "pad": gen_pad(LEN), "hats": gen_hats(LEN)}

    mix = [sum(stems[name][i] for name in stems) for i in range(LEN)]

    # inject the defect: bass region bounced one sample late at the cut
    a, b = BUG_REGION
    buggy = list(stems[BUG_STEM])
    for i in range(a, b):
        buggy[i] = stems[BUG_STEM][i - BUG_LAG]
    stems[BUG_STEM] = buggy

    for name, data in stems.items():
        write_wav(os.path.join(outdir, name + ".wav"), [data], SR, F32)
    write_wav(os.path.join(outdir, "mix.wav"), [mix], SR, F32)

    with open(os.path.join(outdir, "cuts.json"), "w") as fh:
        json.dump({"cuts": CUTS}, fh, indent=2)
    with open(os.path.join(outdir, "session.json"), "w") as fh:
        json.dump({"stems": {name: {"start_sample": 0, "delay_comp": 0,
                                    "gain": 1.0} for name in stems}},
                  fh, indent=2)
    with open(os.path.join(outdir, "fixture_truth.json"), "w") as fh:
        json.dump({"bug_stem": BUG_STEM, "region": list(BUG_REGION),
                   "lag": BUG_LAG}, fh, indent=2)
    print("fixture written to", outdir)
    print("injected bug: %s region %s lag %+d sample(s)"
          % (BUG_STEM, BUG_REGION, BUG_LAG))


if __name__ == "__main__":
    main()
