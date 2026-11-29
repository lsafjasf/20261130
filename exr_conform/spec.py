"""AOV contract: which channels each declared AOV requires and which
pixel types are acceptable. Loaded from a JSON spec file.

Example spec:
{
  "aovs": {
    "beauty": {"channels": ["R", "G", "B"], "types": ["half", "float"]},
    "depth":  {"channels": ["Z"],           "types": ["float"]},
    "matte":  {"channels": ["A"],           "types": ["half", "float"]}
  }
}

A channel entry may itself be a list of alternatives, e.g.
["A", "matte.A"] means either name satisfies the requirement.
"""

from __future__ import annotations

import json
from dataclasses import dataclass


class SpecError(Exception):
    pass


@dataclass(frozen=True)
class AovRequirement:
    name: str
    channel_slots: tuple
    allowed_types: frozenset


@dataclass(frozen=True)
class AovSpec:
    aovs: tuple

    @property
    def names(self):
        return tuple(a.name for a in self.aovs)


def load_spec(path: str) -> AovSpec:
    with open(path, "r", encoding="utf-8") as fh:
        raw = json.load(fh)
    if not isinstance(raw, dict) or "aovs" not in raw:
        raise SpecError(f"{path}: spec must be an object with an 'aovs' key")
    aovs = []
    for name, body in raw["aovs"].items():
        channels = body.get("channels")
        types = body.get("types")
        if not channels or not types:
            raise SpecError(f"{path}: AOV {name!r} needs 'channels' and 'types'")
        slots = []
        for entry in channels:
            if isinstance(entry, str):
                slots.append((entry,))
            elif isinstance(entry, list) and entry and all(
                isinstance(e, str) for e in entry
            ):
                slots.append(tuple(entry))
            else:
                raise SpecError(
                    f"{path}: AOV {name!r} bad channel entry {entry!r}"
                )
        aovs.append(
            AovRequirement(
                name=name,
                channel_slots=tuple(slots),
                allowed_types=frozenset(types),
            )
        )
    if not aovs:
        raise SpecError(f"{path}: spec declares no AOVs")
    return AovSpec(aovs=tuple(aovs))
