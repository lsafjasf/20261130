#!/usr/bin/env bash
# Manual per-segment comp decisions for line L-20261130-01.
# Each assignment is a deliberate editor choice with a reason; the tool never
# auto-selects a take. Word picks span all three punch-in takes.
set -euo pipefail

PLAN="demo/comp/line01.plan.json"
CT="uv run comp-tool"

# Leading breath: take A has the cleanest room tone at the head.
$CT assign --plan "$PLAN" --segment b01 --take take_a --note "head room tone; lowest noise floor"

# Word 1: take B delivery sits slightly forward after latency compensation.
$CT assign --plan "$PLAN" --segment w01 --take take_b --note "onset tightest after 15ms delay comp"
$CT assign --plan "$PLAN" --segment b02 --take take_a --note "natural inhale, no mic rumble"

# Word 2: take C timbre matches the intended softer dynamic.
$CT assign --plan "$PLAN" --segment w02 --take take_c --note "softer dynamic chosen for phrasing"
$CT assign --plan "$PLAN" --segment b03 --take take_b --note "breath length matches phrase pacing"

# Word 3: take B collapses here (synthetic flaw) -> use take A.
$CT assign --plan "$PLAN" --segment w03 --take take_a --note "take_b word-3 level collapse rejected"
$CT assign --plan "$PLAN" --segment b04 --take take_a --note "quietest gap, keeps edit point hidden"

# Word 4: take B mid-line energy is best.
$CT assign --plan "$PLAN" --segment w04 --take take_b --note "strongest sustained energy"
$CT assign --plan "$PLAN" --segment b05 --take take_c --note "audible exhale kept for realism"

# Word 5: take C ending is weak/clipped -> use take A.
$CT assign --plan "$PLAN" --segment w05 --take take_a --note "take_c word-5 weakness rejected"
$CT assign --plan "$PLAN" --segment b06 --take take_a --note "tail silence for clean release"
