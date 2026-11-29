"""Render the cross-department conform report.

The report leads with the first divergence point on the program
timeline, then lists every interface divergence in timeline order with
its root-cause chain through the event graph.
"""

from __future__ import annotations

from collections import Counter

from .graph import EventGraph
from .model import format_timecode


def render_text(g: EventGraph, divergences: list, timeline_fps) -> str:
    lines = []
    lines.append("=" * 72)
    lines.append("CROSS-DEPARTMENT CONFORM REPORT")
    lines.append("=" * 72)

    dept_counts = Counter(k.split(":")[0] for k in g.nodes)
    rel_counts = Counter(e.rel for e in g.edges)
    lines.append("")
    lines.append("EVENT GRAPH")
    lines.append(
        "  nodes: "
        + ", ".join(f"{d}={n}" for d, n in sorted(dept_counts.items()))
    )
    lines.append(
        "  edges: "
        + (", ".join(f"{r}={n}" for r, n in sorted(rel_counts.items())) or "none")
    )
    lines.append(
        f"  program length: {g.program_end} frames "
        f"(start {g.program_start_tc})"
    )

    lines.append("")
    if not divergences:
        lines.append("RESULT: PASS - no interface divergences detected")
        return "\n".join(lines)

    first = divergences[0]
    lines.append("FIRST DIVERGENCE POINT")
    lines.append(
        f"  program frame {first.rec_in} "
        f"({format_timecode(first.rec_in, timeline_fps)} rel. program start)"
    )
    lines.append(f"  check : {first.check} [{' x '.join(first.depts)}]")
    lines.append(f"  what  : {first.message}")
    if first.root_cause:
        lines.append(f"  cause : {first.root_cause}")
    if first.chain:
        lines.append(f"  chain : {' -> '.join(first.chain)}")

    lines.append("")
    lines.append(f"ALL DIVERGENCES ({len(divergences)})")
    for i, d in enumerate(divergences, 1):
        lines.append(
            f"  {i:2d}. [f{d.rec_in:>7}] {d.check:<22} "
            f"{'x'.join(d.depts):<13} {d.message}"
        )
    lines.append("")
    lines.append(
        f"RESULT: FAIL - {len(divergences)} interface divergence(s); "
        f"per-department reports may still pass individually"
    )
    return "\n".join(lines)

