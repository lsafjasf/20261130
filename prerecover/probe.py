from __future__ import annotations

import json
import os
import subprocess
from pathlib import Path
from typing import Any

from .models import (
    AudioInfo,
    AudioSampleInfo,
    MediaInfo,
    PacketInfo,
    RecoveryError,
    VideoInfo,
)


def _binary(env_name: str, default: str) -> str:
    return os.environ.get(env_name, default)


def _as_float(value: Any) -> float | None:
    if value in (None, "", "N/A"):
        return None
    try:
        return float(value)
    except (TypeError, ValueError):
        return None


def _as_int(value: Any) -> int | None:
    if value in (None, "", "N/A"):
        return None
    try:
        return int(value)
    except (TypeError, ValueError):
        return None


def run_ffprobe(args: list[str], *, timeout: float = 120.0) -> dict[str, Any]:
    command = [
        _binary("FFPROBE_BIN", "ffprobe"),
        "-v",
        "error",
        "-of",
        "json",
        *args,
    ]
    try:
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise RecoveryError("ffprobe not found; install FFmpeg first") from exc
    except subprocess.TimeoutExpired as exc:
        raise RecoveryError("ffprobe timed out while reading the source") from exc

    if result.returncode != 0:
        message = result.stderr.strip() or "ffprobe failed without diagnostics"
        raise RecoveryError(f"ffprobe could not read the source: {message}")
    try:
        return json.loads(result.stdout)
    except json.JSONDecodeError as exc:
        raise RecoveryError("ffprobe returned invalid JSON") from exc


def _packet(raw: dict[str, Any]) -> PacketInfo:
    flags = str(raw.get("flags") or "")
    return PacketInfo(
        pts=_as_float(raw.get("pts_time")),
        dts=_as_float(raw.get("dts_time")),
        duration=_as_float(raw.get("duration_time")),
        keyframe="K" in flags,
        pos=_as_int(raw.get("pos")),
        size=_as_int(raw.get("size")),
    )


def _packets(stream_index: int, path: Path) -> list[PacketInfo]:
    data = run_ffprobe(
        [
            "-select_streams",
            str(stream_index),
            "-show_entries",
            "packet=pts_time,dts_time,duration_time,flags,pos,size",
            str(path),
        ]
    )
    return [_packet(item) for item in data.get("packets", [])]


def _first_audio_sample(
    stream_index: int,
    sample_rate: int,
    path: Path,
) -> AudioSampleInfo | None:
    data = run_ffprobe(
        [
            "-select_streams",
            str(stream_index),
            "-read_intervals",
            "%+#1",
            "-show_entries",
            "frame=pts_time,duration_time,nb_samples,sample_rate",
            str(path),
        ]
    )
    frames = data.get("frames", [])
    if not frames:
        return None
    frame = frames[0]
    pts = _as_float(frame.get("pts_time"))
    if pts is None:
        return None
    return AudioSampleInfo(
        pts=pts,
        duration=_as_float(frame.get("duration_time")),
        nb_samples=_as_int(frame.get("nb_samples")),
        sample_rate=_as_int(frame.get("sample_rate")) or sample_rate,
    )


def _frame_rate(value: Any) -> float | None:
    if not value or value == "0/0":
        return None
    try:
        numerator, denominator = str(value).split("/", 1)
        if float(denominator) == 0:
            return None
        return float(numerator) / float(denominator)
    except (TypeError, ValueError):
        return _as_float(value)


def _source_origin(format_data: dict[str, Any], streams: list[dict[str, Any]]) -> float:
    candidates = [_as_float(format_data.get("start_time"))]
    candidates.extend(_as_float(stream.get("start_time")) for stream in streams)
    present = [value for value in candidates if value is not None]
    return min(present) if present else 0.0


def probe_media(path: Path) -> MediaInfo:
    path = path.resolve()
    if not path.is_file():
        raise RecoveryError(f"source does not exist or is not a file: {path}")

    data = run_ffprobe(["-show_format", "-show_streams", str(path)])
    format_data = data.get("format") or {}
    streams = data.get("streams") or []
    start_time = _source_origin(format_data, streams)
    duration = _as_float(format_data.get("duration"))
    if duration is None:
        stream_durations = [_as_float(item.get("duration")) for item in streams]
        duration = max((item for item in stream_durations if item is not None), default=0.0)

    video_raw = next(
        (item for item in streams if item.get("codec_type") == "video"),
        None,
    )
    audio_raw = next(
        (item for item in streams if item.get("codec_type") == "audio"),
        None,
    )

    video: VideoInfo | None = None
    if video_raw is not None:
        index = int(video_raw["index"])
        packets = _packets(index, path)
        ordered = sorted(
            packets,
            key=lambda item: item.pts if item.pts is not None else float("inf"),
        )
        keyframes = sorted(
            (item for item in packets if item.keyframe and item.pts is not None),
            key=lambda item: item.pts or 0.0,
        )
        video = VideoInfo(
            index=index,
            codec=str(video_raw.get("codec_name") or "unknown"),
            width=_as_int(video_raw.get("width")),
            height=_as_int(video_raw.get("height")),
            frame_rate=_frame_rate(
                video_raw.get("avg_frame_rate") or video_raw.get("r_frame_rate")
            ),
            first_packet=ordered[0] if ordered else None,
            keyframes=keyframes,
            packets=ordered,
        )

    audio: AudioInfo | None = None
    if audio_raw is not None:
        index = int(audio_raw["index"])
        rate = _as_int(audio_raw.get("sample_rate")) or 0
        packets = _packets(index, path)
        ordered = sorted(
            packets,
            key=lambda item: item.pts if item.pts is not None else float("inf"),
        )
        audio = AudioInfo(
            index=index,
            codec=str(audio_raw.get("codec_name") or "unknown"),
            sample_rate=rate or None,
            channels=_as_int(audio_raw.get("channels")),
            first_sample=_first_audio_sample(index, rate, path),
            packets=ordered,
            duration=_as_float(audio_raw.get("duration")),
        )

    return MediaInfo(
        path=path,
        start_time=start_time,
        duration=duration,
        video=video,
        audio=audio,
    )
