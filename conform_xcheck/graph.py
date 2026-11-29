"""Cross-department event graph.

Nodes are canonical Events from every department. Edges are typed
interface relations (uses / covers / spans / timed-to). Interface checks
walk these edges; a divergence on an edge means two departments disagree
about the same point on the shared program timeline.
"""

from __future__ import annotations

from collections import defaultdict
from dataclasses import dataclass, field

from .model import DepartmentReport, Event


@dataclass
class Edge:
    src: str          # node key "dept:kind:id"
    dst: str
    rel: str          # uses | covers | spans | timed_to
    depts: tuple


def node_key(ev: Event) -> str:
    return f"{ev.dept}:{ev.kind}:{ev.event_id}"


@dataclass
class EventGraph:
    nodes: dict = field(default_factory=dict)          # key -> Event
    edges: list = field(default_factory=list)          # list[Edge]
    adjacency: dict = field(default_factory=lambda: defaultdict(list))
    program_end: int = 0
    program_start_tc: str = "01:00:00:00"

    def add(self, ev: Event) -> str:
        key = node_key(ev)
        self.nodes[key] = ev
        return key

    def link(self, src: str, dst: str, rel: str):
        a, b = self.nodes[src], self.nodes[dst]
        edge = Edge(src=src, dst=dst, rel=rel, depts=(a.dept, b.dept))
        self.edges.append(edge)
        self.adjacency[src].append(edge)
        self.adjacency[dst].append(edge)

    def neighbors(self, key: str):
        for edge in self.adjacency.get(key, []):
            yield edge, (edge.dst if edge.src == key else edge.src)

    def to_dot(self) -> str:
        lines = ["digraph conform {"]
        for key in sorted(self.nodes):
            ev = self.nodes[key]
            lines.append(f'  "{key}" [label="{ev.dept}\\n{ev.event_id}"];')
        for e in self.edges:
            lines.append(f'  "{e.src}" -> "{e.dst}" [label="{e.rel}"];')
        lines.append("}")
        return "\n".join(lines)


def build_graph(reports: list) -> EventGraph:
    """Merge department reports into one event graph with interface edges."""
    g = EventGraph()
    by_dept = defaultdict(list)
    for rep in reports:
        by_dept[rep.dept].append(rep)
        for ev in rep.events:
            g.add(ev)

    edit = by_dept["edit"][0] if by_dept["edit"] else None
    if edit:
        g.program_end = edit.meta.get("program_end", 0)
        g.program_start_tc = edit.meta.get("program_start_tc", "01:00:00:00")

    # edit shot --uses--> media clip (matched by clip/reel name)
    clips = {k: v for k, v in g.nodes.items() if v.kind == "clip"}
    shots = {k: v for k, v in g.nodes.items() if v.kind == "shot"}
    for skey, shot in shots.items():
        for ckey, clip in clips.items():
            if clip.event_id == shot.attrs.get("clip"):
                g.link(skey, ckey, "uses")

    # vfx plate --covers--> edit shot (matched by shot id)
    for key, ev in list(g.nodes.items()):
        if ev.kind != "plate":
            continue
        skey = f"edit:shot:{ev.event_id}"
        if skey in g.nodes:
            shot = g.nodes[skey]
            ev.rec_in, ev.rec_out = shot.rec_in, shot.rec_out
            g.link(key, skey, "covers")

    # audio stems and subtitle cues anchor to the program timeline itself
    for key, ev in g.nodes.items():
        if ev.kind in ("stem", "cue"):
            g.adjacency.setdefault(key, [])
    return g
