from __future__ import annotations

import json

import pytest

from comp_tool.audioio import load_wav
from comp_tool.plan import PlanError, adjust_boundary, load_plan, validate_plan
from comp_tool.render import render_comp
from comp_tool.scaffold import build_skeleton


def _assign(plan, mapping: dict[str, str]) -> None:
    for segment in plan.segments:
        if segment.id in mapping:
            segment.take = mapping[segment.id]
            segment.note = f"manual assignment to {mapping[segment.id]}"


def test_skeleton_segments_are_unassigned(tone_takes):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    assert len(plan.segments) >= 3
    assert all(segment.take is None for segment in plan.segments)
    assert plan.policy["allow_single_take_line"] is False


def test_validation_rejects_unassigned_and_single_take(tone_takes):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    problems = validate_plan(plan)
    assert any("unassigned" in problem for problem in problems)

    _assign(plan, {segment.id: "take_0" for segment in plan.segments})
    problems = validate_plan(plan)
    assert any("whole-line" in problem for problem in problems)


def test_validation_accepts_multi_take_word_selection(tone_takes):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    words = [segment.id for segment in plan.segments if segment.kind == "word"]
    for index, segment in enumerate(plan.segments):
        segment.take = f"take_{index % 3}"
        segment.note = "manual"
    assert len({plan.segments[i].take for i, _ in enumerate(words)}) > 1
    assert validate_plan(plan) == []


def test_adjust_boundary_keeps_duration_and_records_history(tone_takes):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    first, second = plan.segments[0], plan.segments[1]
    boundary_time = first.timeline_end
    adjust_boundary(plan, second.id, "start", boundary_time + 0.01, "nudge")
    assert first.timeline_end == pytest.approx(boundary_time + 0.01)
    assert second.timeline_start == pytest.approx(boundary_time + 0.01)
    assert first.boundary_history[-1]["reason"] == "nudge"
    assert second.boundary_history[-1]["paired_segment"] == second.id
    tiling_problems = [
        problem for problem in validate_plan(plan) if "tile" in problem or "invert" in problem
    ]
    assert tiling_problems == []


def test_adjust_boundary_rejects_inversion(tone_takes):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    segment = plan.segments[1]
    with pytest.raises(PlanError):
        adjust_boundary(plan, segment.id, "start", segment.timeline_end + 1.0, "bad")


def test_render_end_to_end_and_report_provenance(tone_takes, tmp_path):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    for index, segment in enumerate(plan.segments):
        segment.take = f"take_{index % 3}"
        segment.note = "editor pick"
    plan_path = tmp_path / "plan.json"
    plan.save(plan_path)
    assert validate_plan(load_plan(plan_path)) == []

    out = tmp_path / "comp.wav"
    report = render_comp(plan, out)
    rendered, rate = load_wav(out)
    assert rate == plan.sample_rate
    assert rendered.size > 0
    assert len(report["segments"]) == len(plan.segments)
    assert len(set(report["distinct_word_takes"])) > 1
    assert all(item["take"] for item in report["segments"])
    report_file = tmp_path / "report.json"
    report_file.write_text(json.dumps(report))
    assert json.loads(report_file.read_text())["line_id"] == "L1"


def test_render_refuses_single_take_whole_line(tone_takes, tmp_path):
    plan = build_skeleton("L1", tone_takes[0], tone_takes)
    for segment in plan.segments:
        segment.take = "take_0"
        segment.note = "illegal auto pick"
    with pytest.raises(ValueError, match="whole-line"):
        render_comp(plan, tmp_path / "should_not_exist.wav")
    assert not (tmp_path / "should_not_exist.wav").exists()
