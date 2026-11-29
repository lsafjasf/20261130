"""Parsers that normalize each department's report into canonical Events.

Supported inputs:
  edit  : CMX3600-style EDL text
  media : JSON source-media manifest
  audio : JSON stem QC report (sample counts at a declared sample rate)
  subs  : SRT subtitle file
  vfx   : JSON plate pull list
"""

from __future__ import annotations

import json
import re
from fractions import Fraction

from .model import (
    DepartmentReport,
    Event,
    parse_fps,
    parse_timecode,
)

EDL_LINE = re.compile(
    r"^\s*(\d{3,})\s+(\S+)\s+(\S+)\s+(\S+)\s+"
    r"(\d{2}:\d{2}:\d{2}[:;]\d{2})\s+(\d{2}:\d{2}:\d{2}[:;]\d{2})\s+"
    r"(\d{2}:\d{2}:\d{2}[:;]\d{2})\s+(\d{2}:\d{2}:\d{2}[:;]\d{2})"
)

SRT_TIME = re.compile(
    r"(\d{2}):(\d{2}):(\d{2})[,.](\d{3})\s*-->\s*(\d{2}):(\d{2}):(\d{2})[,.](\d{3})"
)


def _to_program(frames_abs: int, program_start: int) -> int:
    return frames_abs - program_start


def parse_edl(text: str, fps="23.976", program_start_tc="01:00:00:00") -> DepartmentReport:
    """Parse a CMX3600 subset: cut-only video events with clip reel names."""
    fps = parse_fps(fps)
    program_start = parse_timecode(program_start_tc, fps)
    rep = DepartmentReport(
        dept="edit",
        timeline_fps=fps,
        meta={"program_start_tc": program_start_tc, "program_start": program_start},
    )
    for line in text.splitlines():
        m = EDL_LINE.match(line)
        if not m:
            continue
        num, clip, _track, _trans, s_in, s_out, r_in, r_out = m.groups()
        src_in_tc, src_out_tc = s_in.replace(";", ":"), s_out.replace(";", ":")
        rec_in = _to_program(parse_timecode(r_in, fps), program_start)
        rec_out = _to_program(parse_timecode(r_out, fps), program_start)
        shot_id = f"SH{int(num):04d}"
        rep.events.append(Event(
            dept="edit", kind="shot", event_id=shot_id,
            rec_in=rec_in, rec_out=rec_out, fps=fps,
            attrs={
                "clip": clip,
                "src_in_tc": src_in_tc,
                "src_out_tc": src_out_tc,
                "src_in": parse_timecode(src_in_tc, fps),
                "src_out": parse_timecode(src_out_tc, fps),
            },
        ))
        rep.events.append(Event(
            dept="edit", kind="cut", event_id=f"CUT{int(num):04d}",
            rec_in=rec_in, rec_out=rec_in, fps=fps,
            attrs={"shot": shot_id},
        ))
    rep.meta["program_end"] = max((e.rec_out for e in rep.events), default=0)
    return rep


def parse_media_manifest(data: dict) -> DepartmentReport:
    """Source-media manifest: one entry per clip with its own fps + TC range."""
    rep = DepartmentReport(dept="media", timeline_fps=parse_fps(data["fps"]))
    for c in data["clips"]:
        clip_fps = parse_fps(c.get("fps", data["fps"]))
        tc_start = parse_timecode(c["tc_start"], clip_fps)
        tc_end = parse_timecode(c["tc_end"], clip_fps)
        rep.events.append(Event(
            dept="media", kind="clip", event_id=c["clip"],
            rec_in=tc_start, rec_out=tc_end, fps=clip_fps,
            attrs={
                "tc_start_tc": c["tc_start"],
                "tc_end_tc": c["tc_end"],
                "reel": c.get("reel", c["clip"]),
            },
        ))
    return rep


def parse_audio_qc(data: dict, program_start_tc="01:00:00:00") -> DepartmentReport:
    """Stem QC: sample-accurate durations converted to program frames."""
    fps = parse_fps(data["timeline_fps"])
    sr = int(data["sample_rate"])
    program_start = parse_timecode(program_start_tc, fps)
    rep = DepartmentReport(
        dept="audio", timeline_fps=fps,
        meta={"sample_rate": sr, "program_start": program_start},
    )
    for s in data["stems"]:
        start_abs = parse_timecode(s["start_tc"], fps)
        # samples -> seconds -> program frames (round to nearest frame)
        dur_frames = int(Fraction(int(s["samples"]), sr) * fps + Fraction(1, 2))
        rec_in = _to_program(start_abs, program_start)
        rep.events.append(Event(
            dept="audio", kind="stem", event_id=s["name"],
            rec_in=rec_in, rec_out=rec_in + dur_frames, fps=fps,
            attrs={"samples": int(s["samples"]), "channels": s.get("channels", 2)},
        ))
    return rep


def parse_srt(text: str, fps="23.976") -> DepartmentReport:
    """SRT cues; cue times are relative to program start (frame 0)."""
    fps = parse_fps(fps)
    rep = DepartmentReport(dept="subs", timeline_fps=fps)
    idx = 0
    for block in re.split(r"\n\s*\n", text.strip()):
        m = SRT_TIME.search(block)
        if not m:
            continue
        idx += 1
        g = [int(x) for x in m.groups()]
        t_in = Fraction((g[0] * 60 + g[1]) * 60 + g[2], 1) + Fraction(g[3], 1000)
        t_out = Fraction((g[4] * 60 + g[5]) * 60 + g[6], 1) + Fraction(g[7], 1000)
        text_lines = [l for l in block.splitlines() if l.strip() and not SRT_TIME.search(l)]
        cue_text = " ".join(text_lines[1:]) if len(text_lines) > 1 else ""
        rep.events.append(Event(
            dept="subs", kind="cue", event_id=f"CUE{idx:04d}",
            rec_in=int(t_in * fps + Fraction(1, 2)),
            rec_out=int(t_out * fps + Fraction(1, 2)),
            fps=fps,
            attrs={"text": cue_text.strip(), "seconds_in": t_in, "seconds_out": t_out},
        ))
    return rep


def parse_vfx_plates(data: dict) -> DepartmentReport:
    """VFX plate pull list; plates are linked to edit shots by shot id."""
    fps = parse_fps(data["fps"])
    rep = DepartmentReport(dept="vfx", timeline_fps=fps)
    for p in data["plates"]:
        rep.events.append(Event(
            dept="vfx", kind="plate", event_id=p["shot"],
            rec_in=0, rec_out=0, fps=fps,  # resolved against edit in graph build
            attrs={
                "clip": p.get("clip"),
                "first_frame_tc": p["first_frame_tc"],
                "frame_count": int(p["frame_count"]),
                "head_handle": int(p.get("head_handle", 0)),
                "tail_handle": int(p.get("tail_handle", 0)),
                "version": p.get("version", "v001"),
            },
        ))
    return rep


def load_department(dept: str, path: str, **kw) -> DepartmentReport:
    with open(path, "r", encoding="utf-8") as fh:
        raw = fh.read()
    if dept == "edit":
        return parse_edl(raw, **kw)
    if dept == "subs":
        return parse_srt(raw, **kw)
    data = json.loads(raw)
    if dept == "media":
        return parse_media_manifest(data)
    if dept == "audio":
        return parse_audio_qc(data, **kw)
    if dept == "vfx":
        return parse_vfx_plates(data)
    raise ValueError(f"unknown department: {dept}")
