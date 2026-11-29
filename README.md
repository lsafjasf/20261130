# 20261130

Repository initialized for 20261130.

## stemalign

`stemalign.py` verifies multi-stem resynthesis against a reference mix:
it measures every stem's start sample, delay compensation and gain per
region (delimited by cut points), locates the first inconsistent sample,
and repairs only the affected regions - untouched samples round-trip
bit-exactly (PCM 16/24/32 and float32 WAV, mono or multichannel).

```sh
# reproduce the demo session (4 stems + mix, bass bounced 1 sample late
# at the 16000 cut point)
python3 make_fixture.py

# locate the first inconsistency and attribute it to a stem/region
python3 stemalign.py analyze --mix session/mix.wav \
    --stems session/kick.wav session/bass.wav session/pad.wav session/hats.wav \
    --cuts session/cuts.json --session session/session.json

# repair only the affected region(s) into session/fixed/
python3 stemalign.py fix --mix session/mix.wav \
    --stems session/kick.wav session/bass.wav session/pad.wav session/hats.wav \
    --cuts session/cuts.json --session session/session.json \
    --out-dir session/fixed --json session/fix_report.json
```

- `cuts.json`: `{"cuts": [<sample index>, ...]}` region boundaries.
- `session.json`: declared per-stem `start_sample`, `delay_comp`, `gain`
  that the measurements are checked against.
- Reported `lag` is in samples, positive = stem sits late versus the mix.
