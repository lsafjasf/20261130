"""Command line interface for word/breath punch-in comping."""

from __future__ import annotations

import argparse
import json
import sys
from pathlib import Path

from .analysis import analyze_take, estimate_latency, nearest_zero_crossing
from .audioio import load_wav, samples_to_sec
from .plan import PlanError, adjust_boundary, load_plan, validate_plan
from .render import render_comp
from .scaffold import build_skeleton


def _write_json(path: Path, payload: dict | list) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(json.dumps(payload, ensure_ascii=False, indent=2), encoding="utf-8")


def cmd_analyze(args: argparse.Namespace) -> int:
    out_dir = Path(args.out)
    for wav in args.wavs:
        data, sample_rate = load_wav(wav)
        result = analyze_take(Path(wav).stem, data, sample_rate, gap_db=args.gap_db)
        target = out_dir / f"{Path(wav).stem}.analysis.json"
        _write_json(target, result)
        print(
            f"{wav}: {result['word_count']} words, {result['breath_count']} "
            f"breath gaps -> {target}"
        )
    return 0


def cmd_latency(args: argparse.Namespace) -> int:
    ref, rate = load_wav(args.ref)
    candidate, candidate_rate = load_wav(args.candidate)
    if rate != candidate_rate:
        print("error: sample rates differ", file=sys.stderr)
        return 2
    result = estimate_latency(ref, candidate, rate, max_ms=args.max_ms)
    print(json.dumps(result, indent=2))
    if args.update_plan and result["warning"]:
        print(f"refusing to update plan: {result['warning']}", file=sys.stderr)
        return 1
    if args.update_plan:
        plan = load_plan(args.update_plan)
        name = Path(args.candidate).stem
        for take in plan.takes:
            if take.name == name:
                take.latency_seconds = result["lag_seconds"]
        plan.save(args.update_plan)
        print(f"updated latency for '{name}' in {args.update_plan}")
    return 0


def cmd_scaffold(args: argparse.Namespace) -> int:
    plan = build_skeleton(
        line_id=args.line,
        reference_path=args.ref,
        take_paths=args.takes,
        gap_db=args.gap_db,
        default_fade_ms=args.fade_ms,
    )
    plan.save(args.out)
    print(
        f"skeleton with {len(plan.segments)} unassigned segments -> {args.out}; "
        "assign each segment before rendering"
    )
    return 0


def cmd_assign(args: argparse.Namespace) -> int:
    plan = load_plan(args.plan)
    segment = next((item for item in plan.segments if item.id == args.segment), None)
    if segment is None:
        raise PlanError(f"unknown segment: {args.segment}")
    if args.take not in plan.take_names():
        raise PlanError(f"unknown take: {args.take}")
    segment.take = args.take
    if args.note:
        segment.note = args.note
    else:
        segment.note = f"manual assignment to {args.take}"
    plan.save(args.plan)
    print(f"{args.segment} -> {args.take}")
    return 0


def cmd_adjust(args: argparse.Namespace) -> int:
    plan = load_plan(args.plan)
    adjust_boundary(plan, args.segment, args.edge, args.time, args.reason, plan.sample_rate)
    plan.save(args.plan)
    print(f"{args.segment} {args.edge} moved to {args.time:.4f}s ({args.reason})")
    return 0


def cmd_snap(args: argparse.Namespace) -> int:
    plan = load_plan(args.plan)
    segment = next((item for item in plan.segments if item.id == args.segment), None)
    if segment is None or not segment.take:
        raise PlanError(f"segment {args.segment} missing or unassigned")
    data, rate = load_wav(plan.take_by_name(segment.take).path)
    current = segment.source_start if args.edge == "start" else segment.source_end
    snapped_sample = nearest_zero_crossing(data, int(round(current * rate)), args.search_ms, rate)
    snapped_time = samples_to_sec(snapped_sample, rate)
    adjust_boundary(
        plan, args.segment, args.edge, snapped_time,
        f"zero-crossing snap ({args.search_ms}ms window)", rate,
    )
    plan.save(args.plan)
    print(f"{args.segment} {args.edge} snapped to {snapped_time:.6f}s")
    return 0


def cmd_validate(args: argparse.Namespace) -> int:
    plan = load_plan(args.plan)
    problems = validate_plan(plan)
    if problems:
        for problem in problems:
            print(f"FAIL: {problem}", file=sys.stderr)
        return 1
    print(f"OK: {len(plan.assigned_segments())} segments, policy satisfied")
    return 0


def cmd_render(args: argparse.Namespace) -> int:
    plan = load_plan(args.plan)
    report = render_comp(plan, args.out)
    report_path = Path(args.report) if args.report else Path(args.out).with_suffix(".report.json")
    _write_json(report_path, report)
    print(
        f"rendered {report['frames']} samples from {len(report['segments'])} segments; "
        f"word takes: {', '.join(report['distinct_word_takes'])}; report -> {report_path}"
    )
    return 0


def build_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(prog="comp-tool", description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)

    analyze = sub.add_parser("analyze", help="detect word/breath regions in takes")
    analyze.add_argument("wavs", nargs="+")
    analyze.add_argument("--out", default="analysis")
    analyze.add_argument("--gap-db", type=float, default=None,
                         help="silence threshold in dB; defaults to adaptive noise-floor + 8dB")
    analyze.set_defaults(func=cmd_analyze)

    latency = sub.add_parser("latency", help="estimate monitoring delay between takes")
    latency.add_argument("--ref", required=True)
    latency.add_argument("--candidate", required=True)
    latency.add_argument("--max-ms", type=float, default=250.0)
    latency.add_argument("--update-plan")
    latency.set_defaults(func=cmd_latency)

    scaffold = sub.add_parser("scaffold", help="create unassigned comp skeleton")
    scaffold.add_argument("--line", required=True)
    scaffold.add_argument("--ref", required=True)
    scaffold.add_argument("--takes", nargs="+", required=True)
    scaffold.add_argument("--out", required=True)
    scaffold.add_argument("--gap-db", type=float, default=None)
    scaffold.add_argument("--fade-ms", type=float, default=8.0)
    scaffold.set_defaults(func=cmd_scaffold)

    assign = sub.add_parser("assign", help="manually assign one segment to a take")
    assign.add_argument("--plan", required=True)
    assign.add_argument("--segment", required=True)
    assign.add_argument("--take", required=True)
    assign.add_argument("--note", default="")
    assign.set_defaults(func=cmd_assign)

    adjust = sub.add_parser("adjust", help="move an adjustable boundary")
    adjust.add_argument("--plan", required=True)
    adjust.add_argument("--segment", required=True)
    adjust.add_argument("--edge", choices=["start", "end"], required=True)
    adjust.add_argument("--time", type=float, required=True)
    adjust.add_argument("--reason", required=True)
    adjust.set_defaults(func=cmd_adjust)

    snap = sub.add_parser("snap", help="snap a boundary to nearest zero crossing")
    snap.add_argument("--plan", required=True)
    snap.add_argument("--segment", required=True)
    snap.add_argument("--edge", choices=["start", "end"], required=True)
    snap.add_argument("--search-ms", type=float, default=5.0)
    snap.set_defaults(func=cmd_snap)

    validate = sub.add_parser("validate", help="check plan structure and comp policy")
    validate.add_argument("--plan", required=True)
    validate.set_defaults(func=cmd_validate)

    render = sub.add_parser("render", help="render the comp WAV and provenance report")
    render.add_argument("--plan", required=True)
    render.add_argument("--out", required=True)
    render.add_argument("--report")
    render.set_defaults(func=cmd_render)
    return parser


def main(argv: list[str] | None = None) -> int:
    parser = build_parser()
    args = parser.parse_args(argv)
    try:
        return args.func(args)
    except (PlanError, ValueError, FileNotFoundError) as exc:
        print(f"error: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    raise SystemExit(main())
