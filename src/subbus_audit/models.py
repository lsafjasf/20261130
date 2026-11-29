"""Session data model: subbuses, fold-down matrices, stem routing."""

import json
import math
from dataclasses import dataclass, field

CHANNELS = ("L", "R", "C", "LFE", "Ls", "Rs")
FRONT_CHANNELS = ("L", "R", "C")
SURROUND_CHANNELS = ("Ls", "Rs")

ROLES = ("dialogue", "music", "fx", "bg", "other")


class SessionError(ValueError):
    """Raised when a session file is malformed."""


def db_to_linear(db):
    return 10.0 ** (db / 20.0)


def linear_to_db(value, floor_db=-120.0):
    if value <= 0.0:
        return floor_db
    return max(floor_db, 20.0 * math.log10(value))


@dataclass
class FoldLeg:
    """One source channel's contribution into the stereo fold."""

    gain_l: float = 0.0
    gain_r: float = 0.0
    phase_l_deg: float = 0.0
    phase_r_deg: float = 0.0

    @classmethod
    def from_dict(cls, raw, where):
        if not isinstance(raw, dict):
            raise SessionError(f"{where}: fold leg must be an object")
        leg = cls()
        for key, attr in (
            ("to_L", "gain_l"),
            ("to_R", "gain_r"),
            ("phase_L_deg", "phase_l_deg"),
            ("phase_R_deg", "phase_r_deg"),
        ):
            if key in raw:
                value = raw[key]
                if not isinstance(value, (int, float)):
                    raise SessionError(f"{where}.{key}: must be a number")
                setattr(leg, attr, float(value))
        unknown = set(raw) - {"to_L", "to_R", "phase_L_deg", "phase_R_deg"}
        if unknown:
            raise SessionError(f"{where}: unknown keys {sorted(unknown)}")
        return leg


@dataclass
class Stem:
    name: str = ""
    role: str = "other"
    subbus: str = ""
    channel: str = ""
    rms_dbfs: float = -120.0
    peak_dbfs: float = -120.0

    @classmethod
    def from_dict(cls, raw):
        where = f"stem {raw.get('name', '?')!r}"
        stem = cls()
        stem.name = str(raw.get("name", ""))
        if not stem.name:
            raise SessionError(f"{where}: missing name")
        stem.role = str(raw.get("role", "other"))
        if stem.role not in ROLES:
            raise SessionError(f"{where}: unknown role {stem.role!r}")
        stem.subbus = str(raw.get("subbus", ""))
        stem.channel = str(raw.get("channel", ""))
        if stem.channel not in CHANNELS:
            raise SessionError(f"{where}: unknown channel {stem.channel!r}")
        stem.rms_dbfs = float(raw.get("rms_dbfs", -120.0))
        stem.peak_dbfs = float(raw.get("peak_dbfs", stem.rms_dbfs))
        return stem


@dataclass
class Subbus:
    name: str = ""
    role: str = "other"
    fold: dict = field(default_factory=dict)  # channel -> FoldLeg
    lfe_folded: bool = False

    def leg(self, channel):
        return self.fold.get(channel, FoldLeg())


@dataclass
class Session:
    name: str = ""
    standard: str = "loro"
    peak_ceiling_dbfs: float = -1.0
    subbuses: list = field(default_factory=list)
    stems: list = field(default_factory=list)

    def subbus(self, name):
        for bus in self.subbuses:
            if bus.name == name:
                return bus
        return None


def _parse_subbus(raw):
    where = f"subbus {raw.get('name', '?')!r}"
    bus = Subbus()
    bus.name = str(raw.get("name", ""))
    if not bus.name:
        raise SessionError(f"{where}: missing name")
    bus.role = str(raw.get("role", "other"))
    if bus.role not in ROLES:
        raise SessionError(f"{where}: unknown role {bus.role!r}")
    fold_raw = raw.get("downmix", {})
    if not isinstance(fold_raw, dict):
        raise SessionError(f"{where}: downmix must be an object")
    for channel, leg_raw in fold_raw.items():
        if channel not in CHANNELS:
            raise SessionError(f"{where}: unknown channel {channel!r}")
        bus.fold[channel] = FoldLeg.from_dict(leg_raw, f"{where}.downmix.{channel}")
    bus.lfe_folded = bool(raw.get("lfe_folded", False))
    return bus


def load_session(path):
    with open(path, "r", encoding="utf-8") as handle:
        raw = json.load(handle)
    if not isinstance(raw, dict):
        raise SessionError("session root must be an object")
    session = Session()
    session.name = str(raw.get("session", ""))
    session.standard = str(raw.get("fold_standard", "loro")).lower()
    if session.standard not in ("loro", "ltrt"):
        raise SessionError(f"unknown fold_standard {session.standard!r}")
    session.peak_ceiling_dbfs = float(raw.get("peak_ceiling_dbfs", -1.0))
    session.subbuses = [_parse_subbus(item) for item in raw.get("subbuses", [])]
    session.stems = [Stem.from_dict(item) for item in raw.get("stems", [])]
    known = {bus.name for bus in session.subbuses}
    for stem in session.stems:
        if stem.subbus not in known:
            raise SessionError(
                f"stem {stem.name!r}: routes to unknown subbus {stem.subbus!r}"
            )
    return session
