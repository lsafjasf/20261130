# 20261130

Repository initialized for 20261130.

## cdl_check.py

On-set ASC CDL verifier. Parses `Slope` / `Offset` / `Power` / `Saturation`
from a sidecar (`.cdl` / `.ccc` XML or `.json`), applies the grade in both
pipeline orders, and proves the original camera media was not baked.

```sh
python3 cdl_check.py --sidecar look.cdl \
    --original A001C001.mov --proxy A001C001_proxy.mp4 \
    [--transfer gamma24|rec709] [--tolerance 0.001] [--from-media]
```

- Proxy order: `linear -> CDL matrix -> transfer`; original order:
  `linear -> transfer -> CDL matrix`. Max delta and RMSE are reported.
- Originals/proxies are opened read-only and sha256-hashed before and
  after; any change blocks the run.
- Exit codes: `0` orders agree, `1` orders diverge, `2` BLOCKED
  (missing/invalid CDL parameter, unreadable sidecar, missing media,
  or media modified). Missing parameters always block.

Fixtures for a smoke test live in `tests/fixtures/`.
