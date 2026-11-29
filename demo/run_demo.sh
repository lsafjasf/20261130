#!/usr/bin/env bash
# End-to-end punch-in comping demo. Run from the repository root.
set -euo pipefail

# This sandbox routes PyPI through a local proxy that is down; drop proxy vars
# so uv uses the configured direct mirror. Harmless where no proxy is set.
unset http_proxy https_proxy all_proxy HTTP_PROXY HTTPS_PROXY ALL_PROXY 2>/dev/null || true

rm -rf demo/takes demo/analysis demo/comp
mkdir -p demo/comp

echo "== 1. synthesize three punch-in takes (latency, breath, flaws) =="
uv run python demo/make_demo_takes.py

echo "== 2. analyze word/breath structure (adaptive silence threshold) =="
uv run comp-tool analyze demo/takes/*.wav --out demo/analysis

echo "== 3. build an unassigned comp skeleton from take A =="
uv run comp-tool scaffold \
  --line L-20261130-01 \
  --ref demo/takes/take_a.wav \
  --takes demo/takes/take_a.wav demo/takes/take_b.wav demo/takes/take_c.wav \
  --out demo/comp/line01.plan.json --fade-ms 10

echo "== 4. measure monitoring latency vs take A and compensate =="
uv run comp-tool latency --ref demo/takes/take_a.wav --candidate demo/takes/take_b.wav \
  --update-plan demo/comp/line01.plan.json
uv run comp-tool latency --ref demo/takes/take_a.wav --candidate demo/takes/take_c.wav \
  --update-plan demo/comp/line01.plan.json

echo "== 5. manual per-segment take assignment (no whole-line auto-pick) =="
bash demo/assign_segments.sh

echo "== 6. adjust one boundary and snap another to a zero crossing =="
uv run comp-tool adjust --plan demo/comp/line01.plan.json --segment w02 --edge start \
  --time 0.785 --reason "hide B->C timbre change inside breath"
uv run comp-tool snap --plan demo/comp/line01.plan.json --segment w03 --edge start --search-ms 5

echo "== 7. validate policy and render the comp with provenance report =="
uv run comp-tool validate --plan demo/comp/line01.plan.json
uv run comp-tool render --plan demo/comp/line01.plan.json \
  --out demo/comp/line01.comp.wav --report demo/comp/line01.report.json

echo "== 8. verify no phase discontinuity at any edit point =="
uv run python demo/check_continuity.py

echo "demo complete: demo/comp/line01.comp.wav + line01.report.json"
