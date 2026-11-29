from __future__ import annotations

from dataclasses import dataclass, field
from pathlib import Path
from typing import Any


@dataclass(frozen=True)
class PacketInfo:
    pts: float | None
    dts: float | None
    duration: float | None
    keyframe: bool
    pos: int | None = None
    size: int | None = None

    def as_dict(self) -> dict[str, Any]:
        return {
            "pts_seconds": self.pts,
            "dts_seconds": self.dts,
            "duration_seconds": self.duration,
            "keyframe": self.keyframe,
            "position_bytes": self.pos,
            "size_bytes": self.size,
        }


@dataclass(frozen=True)
class AudioSampleInfo:
    pts: float
    duration: float | None
    nb_samples: int | None
    sample_rate: int

    def as_dict(self) -> dict[str, Any]:
        return {
            "first_sample_pts_seconds": self.pts,
            "frame_duration_seconds": self.duration,
            "nb_samples": self.nb_samples,
            "sample_rate": self.sample_rate,
        }


@dataclass
class VideoInfo:
    index: int
    codec: str
    width: int | None
    height: int | None
    frame_rate: float | None
    first_packet: PacketInfo | None
    keyframes: list[PacketInfo] = field(default_factory=list)
    packets: list[PacketInfo] = field(default_factory=list)


@dataclass
class AudioInfo:
    index: int
    codec: str
    sample_rate: int | None
    channels: int | None
    first_sample: AudioSampleInfo | None
    packets: list[PacketInfo] = field(default_factory=list)
    duration: float | None = None


@dataclass
class MediaInfo:
    path: Path
    start_time: float
    duration: float
    video: VideoInfo | None
    audio: AudioInfo | None


@dataclass(frozen=True)
class RecoverySelection:
    recover_start: float
    keyframe_anchor: float
    first_keyframe: float | None
    first_audio_sample: float | None
    requested_start: float
    trigger_offset: float
    skipped_keyframes: tuple[float, ...]


class RecoveryError(RuntimeError):
    """A source cannot be exported without concealing missing media."""

    def __init__(self, message: str, *, details: dict[str, Any] | None = None):
        super().__init__(message)
        self.details = details or {}
