"""Impulse-response onset detection and dependency-free WAV loading."""

from __future__ import annotations

import math
import struct
from pathlib import Path

from .errors import ImpulseResponseError
from .model import ImpulseResponse


def detect_onset(samples: tuple[float, ...], threshold: float = 0.05) -> int:
    """Return the first sample reaching ``threshold`` times the peak magnitude.

    The threshold makes the detector independent of overall IR gain. A silent
    response is rejected because a missing measurement is not zero latency.
    """
    if not samples:
        raise ImpulseResponseError("impulse response is empty")
    if not 0 < threshold <= 1:
        raise ImpulseResponseError("onset threshold must be in (0, 1]")
    peak = 0.0
    for sample in samples:
        if not math.isfinite(sample):
            raise ImpulseResponseError("impulse response contains NaN or infinity")
        peak = max(peak, abs(sample))
    if peak == 0.0:
        raise ImpulseResponseError("impulse response is silent; latency is unmeasurable")
    edge = peak * threshold
    for index, sample in enumerate(samples):
        if abs(sample) >= edge:
            return index
    raise ImpulseResponseError("no impulse onset found")


def measure_latency(
    impulse_response: ImpulseResponse,
    project_sample_rate: float,
) -> float:
    """Measure onset latency in project-rate samples."""
    if project_sample_rate <= 0 or not math.isfinite(project_sample_rate):
        raise ImpulseResponseError("project sample rate must be positive")
    onset = detect_onset(impulse_response.samples, impulse_response.onset_threshold)
    if impulse_response.sample_rate is None:
        return float(onset)
    return onset * project_sample_rate / impulse_response.sample_rate


def load_impulse_response(
    path: str | Path,
    *,
    onset_threshold: float = 0.05,
) -> ImpulseResponse:
    """Load a PCM or IEEE-float WAV file and average channels to mono."""
    raw = Path(path).read_bytes()
    data = _find_chunk(raw, b"data")
    format_tag, channels, sample_rate, bits = _read_fmt(raw)
    values = _decode_pcm(data, format_tag, channels, bits)
    return ImpulseResponse.from_samples(
        values,
        sample_rate=sample_rate,
        onset_threshold=onset_threshold,
    )


def _find_chunk(payload: bytes, wanted: bytes) -> bytes:
    if len(payload) < 12 or payload[:4] != b"RIFF" or payload[8:12] != b"WAVE":
        raise ImpulseResponseError("not a RIFF/WAVE file")
    offset = 12
    while offset + 8 <= len(payload):
        chunk_id = payload[offset : offset + 4]
        size = struct.unpack_from("<I", payload, offset + 4)[0]
        start = offset + 8
        end = start + size
        if end > len(payload):
            raise ImpulseResponseError("truncated WAV chunk")
        if chunk_id == wanted:
            return payload[start:end]
        offset = end + (size & 1)
    raise ImpulseResponseError(f"WAV is missing the {wanted.decode()} chunk")


def _read_fmt(payload: bytes) -> tuple[int, int, float, int]:
    fmt = _find_chunk(payload, b"fmt ")
    if len(fmt) < 16:
        raise ImpulseResponseError("WAV fmt chunk is truncated")
    format_tag, channels, sample_rate, _, _, bits = struct.unpack_from("<HHIIHH", fmt)
    if format_tag == 0xFFFE:
        if len(fmt) < 40:
            raise ImpulseResponseError("WAVE_FORMAT_EXTENSIBLE fmt chunk is truncated")
        format_tag = struct.unpack_from("<H", fmt, 24)[0]
    if channels <= 0 or sample_rate <= 0:
        raise ImpulseResponseError("WAV must have channels and a positive sample rate")
    if format_tag not in (1, 3):
        raise ImpulseResponseError(f"unsupported WAV format tag {format_tag}")
    if format_tag == 1 and bits not in (8, 16, 24, 32):
        raise ImpulseResponseError(f"unsupported PCM bit depth {bits}")
    if format_tag == 3 and bits not in (32, 64):
        raise ImpulseResponseError(f"unsupported float bit depth {bits}")
    return format_tag, channels, float(sample_rate), bits


def _decode_pcm(data: bytes, format_tag: int, channels: int, bits: int) -> tuple[float, ...]:
    width = bits // 8
    frame_width = width * channels
    if frame_width <= 0 or len(data) % frame_width:
        raise ImpulseResponseError("WAV data is not aligned to whole sample frames")
    frames: list[float] = []
    if format_tag == 3:
        code = "f" if bits == 32 else "d"
        for offset in range(0, len(data), frame_width):
            total = sum(
                struct.unpack_from("<" + code, data, offset + channel * width)[0]
                for channel in range(channels)
            )
            frames.append(total / channels)
        return tuple(frames)

    for offset in range(0, len(data), frame_width):
        total = 0.0
        for channel in range(channels):
            start = offset + channel * width
            if bits == 8:
                value = (data[start] - 128) / 128.0
            elif bits == 16:
                value = struct.unpack_from("<h", data, start)[0] / 32768.0
            elif bits == 24:
                raw = int.from_bytes(data[start : start + 3], "little", signed=False)
                if raw & 0x800000:
                    raw -= 1 << 24
                value = raw / 8388608.0
            else:
                value = struct.unpack_from("<i", data, start)[0] / 2147483648.0
            total += value
        frames.append(total / channels)
    return tuple(frames)

