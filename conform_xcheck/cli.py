"""CLI: build the cross-department event graph and emit the report.

Usage:
    python -m conform_xcheck.cli FIXTURE_DIR [--dot graph.dot]
"""

from __future__ import annotations

import argparse
import os
import sys

from .checks import run_checks
from .graph import build_graph
from .parsers import load_department
from .report import render_text

DEPT_FILES = {
    "edit": ("edit/edl.txt", "edit/edl.json"),
    "media": ("media/manifest.json",),
    "audio": ("audio/stems_qc.json",),
    "subs": ("subs/subs.srt",),
    "vfx": ("vfx/plates.json",),
}


def find_reports(root: str) -> dict:
    found = {}
    for dept, candidates in DEPT_FILES.items():
        for rel in candidates:
            path = os.path.join(root, rel)
            if os.path.exists(path):
                found[dept] = path
                break
    return found


def main(argv=None) -> int:
    ap = argparse.ArgumentParser(description="cross-department conform check")
    ap.add_argument("root", help="directory holding department reports")
    ap.add_argument("--dot", help="write event graph as Graphviz DOT")
    ap.add_argument("--fps", default="23.976", help="edit timeline fps")
    args = ap.parse_args(argv)

    found = find_reports(args.root)
    missing = set(DEPT_FILES) - set(found)
    if missing:
        print(f"missing department reports: {', '.join(sorted(missing))}",
              file=sys.stderr)
        return 2

    kw = {"fps": args.fps}
    reports = [
        load_department(dept, path, **(kw if dept in ("edit", "subs") else {}))
        for dept, path in found.items()
    ]
    graph = build_graph(reports)
    divergences = run_checks(graph)

    edit = next(r for r in reports if r.dept == "edit")
    print(render_text(graph, divergences, edit.timeline_fps))

    if args.dot:
        with open(args.dot, "w", encoding="utf-8") as fh:
            fh.write(graph.to_dot() + "\n")
        print(f"\nevent graph written to {args.dot}")
    return 1 if divergences else 0


if __name__ == "__main__":
    sys.exit(main())

