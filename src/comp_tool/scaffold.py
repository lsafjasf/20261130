"""Build an unassigned comp skeleton from acoustic word/breath analysis.

The skeleton never picks takes: every segment is created with ``take=None``
and must be assigned deliberately by the dialogue editor.
"""

from __future__ import annotations

from pathlib import Path

from .analysis import analyze_take
from .audioio import load_wav
from .plan import CompPlan, Segment, TakeSpec


def build_skeleton(
    line_id: str,
    reference_path: str | Path,
    take_paths: list[str | Path],
    gap_db: float | None = None,
    default_fade_ms: float = 8.0,
) -> CompPlan:
    reference_data, sample_rate = load_wav(reference_path)
    analysis = analyze_take(
        Path(reference_path).stem, reference_data, sample_rate, gap_db=gap_db
    )

    takes = [
        TakeSpec(name=Path(path).stem, path=str(path), latency_seconds=0.0)
        for path in take_paths
    ]
    segments: list[Segment] = []
    word_index = 0
    breath_index = 0
    for region in analysis["regions"]:
        if region["kind"] == "word":
            word_index += 1
            segment_id = f"w{word_index:02d}"
            label = f"word-{word_index}"
        else:
            breath_index += 1
            segment_id = f"b{breath_index:02d}"
            label = f"breath-{breath_index}"
        segments.append(
            Segment(
                id=segment_id,
                kind=region["kind"],
                label=label,
                take=None,
                source_start=region["start"],
                source_end=region["end"],
                timeline_start=region["start"],
                timeline_end=region["end"],
                fade_in_ms=default_fade_ms,
                fade_out_ms=default_fade_ms,
                note="unassigned: editor must pick a source take",
            )
        )

    plan = CompPlan(
        line_id=line_id,
        sample_rate=sample_rate,
        takes=takes,
        segments=segments,
        policy={
            "allow_single_take_line": False,
            "selection_rule": "manual per-segment assignment only; no whole-line auto-pick",
            "gap_db_threshold": analysis["gap_db_threshold"],
            "reference_take": Path(reference_path).stem,
        },
    )
    return plan
