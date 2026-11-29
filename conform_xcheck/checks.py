"""Interface-contract checks across department boundaries.

Each check corresponds to one edge type in the event graph. Every
divergence is stamped with the program-timeline frame where the two
departments first disagree, so the report can be ordered by first
divergence point rather than by department.
"""

from __future__ import annotations

from fractions import Fraction
from statistics import median

from .graph import EventGraph
from .model import Divergence, fps_label, parse_timecode

HALF_FRAME = Fraction(1, 2)


def _drift_per_frame(fps_a, fps_b) -> Fraction:
    """Seconds of drift accumulated per program frame between two rates."""
    return abs(Fraction(1, 1) / fps_a - Fraction(1, 1) / fps_b)


def check_fps_drift(g: EventGraph) -> list:
    """Mismatched frame rates drift; find where sync is first lost."""
    out = []
    edit_fps = None
    for ev in g.nodes.values():
        if ev.dept == "edit" and ev.kind == "shot":
            edit_fps = ev.fps
            break
    if edit_fps is None:
        return out

    for edge in g.edges:
        if edge.rel != "uses":
            continue
        shot, clip = g.nodes[edge.src], g.nodes[edge.dst]
        if shot.fps == clip.fps:
            continue
        drift_frames = _drift_per_frame(shot.fps, clip.fps) * shot.duration * clip.fps
        out.append(Divergence(
            check="fps_drift",
            depts=("edit", "media"),
            rec_in=shot.rec_in,
            message=(
                f"shot {shot.event_id} uses clip {clip.event_id} at "
                f"{fps_label(clip.fps)}fps on a {fps_label(shot.fps)}fps "
                f"timeline; drifts {float(drift_frames):.2f} clip frames "
                f"over the shot"
            ),
            root_cause=(
                f"clip {clip.event_id} conformed at {fps_label(clip.fps)}fps "
                f"but timeline is {fps_label(shot.fps)}fps"
            ),
            chain=[edge.src, edge.dst],
        ))

    for dept in ("audio", "subs", "vfx"):
        rates = {ev.fps for ev in g.nodes.values() if ev.dept == dept}
        for rate in rates:
            if rate == edit_fps or g.program_end == 0:
                continue
            drift = _drift_per_frame(edit_fps, rate) * g.program_end
            per_frame = _drift_per_frame(edit_fps, rate)
            first_bad = int(HALF_FRAME / edit_fps / per_frame) + 1 if per_frame else 0
            out.append(Divergence(
                check="fps_drift",
                depts=("edit", dept),
                rec_in=min(first_bad, g.program_end),
                message=(
                    f"{dept} runs at {fps_label(rate)} vs edit "
                    f"{fps_label(edit_fps)}; sync lost (>half frame) at "
                    f"program frame {first_bad}, total drift "
                    f"{float(drift):.3f}s over program"
                ),
                root_cause=f"{dept} delivered at wrong frame rate",
                chain=["edit:timeline", f"{dept}:timeline"],
            ))
    return out


def check_source_range(g: EventGraph) -> list:
    """edit<->media: shot source TC must exist inside the clip's TC range."""
    out = []
    for edge in g.edges:
        if edge.rel != "uses":
            continue
        shot, clip = g.nodes[edge.src], g.nodes[edge.dst]
        src_in = parse_timecode(shot.attrs["src_in_tc"], clip.fps)
        src_out = parse_timecode(shot.attrs["src_out_tc"], clip.fps)
        if src_in < clip.rec_in or src_out > clip.rec_out:
            out.append(Divergence(
                check="source_range",
                depts=("edit", "media"),
                rec_in=shot.rec_in,
                message=(
                    f"shot {shot.event_id} requests "
                    f"{shot.attrs['src_in_tc']}-{shot.attrs['src_out_tc']} "
                    f"from clip {clip.event_id} which only spans "
                    f"{clip.attrs['tc_start_tc']}-{clip.attrs['tc_end_tc']}"
                ),
                root_cause=f"clip {clip.event_id} does not cover the edited range",
                chain=[edge.src, edge.dst],
            ))
    return out


def check_stem_coverage(g: EventGraph) -> list:
    """audio<->edit: every stem must span the full program, sample-exact."""
    out = []
    stems = [(k, ev) for k, ev in g.nodes.items() if ev.kind == "stem"]
    if not stems or g.program_end == 0:
        return out
    durations = {ev.duration for _, ev in stems}
    if len(durations) > 1:
        shortest = min(stems, key=lambda kv: kv[1].duration)
        out.append(Divergence(
            check="stem_length_mismatch",
            depts=("audio", "audio"),
            rec_in=shortest[1].rec_out,
            message=(
                f"stem {shortest[1].event_id} is "
                f"{max(durations) - min(durations)} frames shorter than the "
                f"longest stem; stems disagree with each other"
            ),
            root_cause=f"stem {shortest[1].event_id} printed short",
            chain=[k for k, _ in stems],
        ))
    for key, ev in stems:
        if ev.rec_in != 0:
            out.append(Divergence(
                check="stem_start",
                depts=("audio", "edit"),
                rec_in=0,
                message=(
                    f"stem {ev.event_id} starts at program frame "
                    f"{ev.rec_in}, not 0"
                ),
                root_cause="stem not aligned to program start",
                chain=[key],
            ))
        gap = g.program_end - ev.rec_out
        if abs(gap) > 1:
            out.append(Divergence(
                check="stem_coverage",
                depts=("audio", "edit"),
                rec_in=min(ev.rec_out, g.program_end),
                message=(
                    f"stem {ev.event_id} "
                    f"{'ends' if gap > 0 else 'overruns'} {abs(gap)} frames "
                    f"{'before' if gap > 0 else 'after'} picture end"
                ),
                root_cause=(
                    f"stem {ev.event_id} duration does not match conformed "
                    f"picture duration"
                ),
                chain=[key, "edit:timeline"],
            ))
    return out


def check_subtitles(g: EventGraph) -> list:
    """subs<->edit: cues must sit inside the cut they were authored for."""
    out = []
    cues = [(k, ev) for k, ev in g.nodes.items() if ev.kind == "cue"]
    cuts = sorted(
        ev.rec_in for ev in g.nodes.values()
        if ev.kind == "cut" and ev.rec_in > 0
    )
    if not cues or g.program_end == 0:
        return out

    for key, ev in cues:
        if ev.rec_out > g.program_end:
            out.append(Divergence(
                check="cue_out_of_bounds",
                depts=("subs", "edit"),
                rec_in=ev.rec_in,
                message=(
                    f"cue {ev.event_id} ends at frame {ev.rec_out}, "
                    f"{ev.rec_out - g.program_end} frames past picture end"
                ),
                root_cause="subtitle reel longer than conformed picture",
                chain=[key, "edit:timeline"],
            ))

    # systematic offset: cue starts sit a constant distance from cut points
    if cuts:
        offsets = []
        for _, ev in cues:
            nearest = min(cuts, key=lambda c: abs(c - ev.rec_in))
            offsets.append(ev.rec_in - nearest)
        med = median(offsets)
        spread = max(offsets) - min(offsets)
        if abs(med) > 2 and spread <= 2:
            first = min(cues, key=lambda kv: kv[1].rec_in)
            out.append(Divergence(
                check="cue_systematic_offset",
                depts=("subs", "edit"),
                rec_in=first[1].rec_in,
                message=(
                    f"all {len(cues)} cues sit {int(med)} frames off the "
                    f"nearest cut (spread {spread}); subtitle reel is "
                    f"shifted as a block"
                ),
                root_cause=(
                    "subtitles authored against a different cut or a "
                    "different program start offset"
                ),
                chain=[k for k, _ in cues] + ["edit:timeline"],
            ))
    return out


def check_vfx_plates(g: EventGraph, required_head=12, required_tail=12) -> list:
    """vfx<->edit: plates must cover shot length plus required handles."""
    out = []
    for edge in g.edges:
        if edge.rel != "covers":
            continue
        plate, shot = g.nodes[edge.src], g.nodes[edge.dst]
        need = shot.duration + required_head + required_tail
        have = plate.attrs["frame_count"]
        if have < need:
            out.append(Divergence(
                check="plate_coverage",
                depts=("vfx", "edit"),
                rec_in=shot.rec_in,
                message=(
                    f"plate {plate.event_id} ({plate.attrs['version']}) has "
                    f"{have} frames; shot needs {shot.duration} + "
                    f"{required_head}/{required_tail} handles = {need}"
                ),
                root_cause=(
                    f"plate {plate.event_id} pulled with insufficient "
                    f"handles ({plate.attrs['head_handle']}/"
                    f"{plate.attrs['tail_handle']} vs "
                    f"{required_head}/{required_tail})"
                ),
                chain=[edge.src, edge.dst],
            ))
        # plate head must land on shot src_in minus head handle
        expected_first = shot.attrs["src_in"] - plate.attrs["head_handle"]
        actual_first = parse_timecode(plate.attrs["first_frame_tc"], plate.fps)
        if actual_first != expected_first:
            out.append(Divergence(
                check="plate_head_tc",
                depts=("vfx", "edit"),
                rec_in=shot.rec_in,
                message=(
                    f"plate {plate.event_id} starts at "
                    f"{plate.attrs['first_frame_tc']} but shot {shot.event_id} "
                    f"src_in {shot.attrs['src_in_tc']} minus "
                    f"{plate.attrs['head_handle']}f handle expects frame "
                    f"{expected_first}"
                ),
                root_cause="plate slate TC does not track back to the edit",
                chain=[edge.src, edge.dst],
            ))
    return out


ALL_CHECKS = (
    check_fps_drift,
    check_source_range,
    check_stem_coverage,
    check_subtitles,
    check_vfx_plates,
)


def run_checks(g: EventGraph) -> list:
    """Run every interface check; return divergences in timeline order."""
    divergences = []
    for check in ALL_CHECKS:
        divergences.extend(check(g))
    divergences.sort(key=lambda d: (d.rec_in, d.check))
    return divergences
