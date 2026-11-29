"""Breath-gap, word-region and monitoring-latency analysis.

All detectors are deterministic and only describe acoustic structure. They do
not score takes or choose between them.
"""

from __future__ import annotations

from dataclasses import dataclass, asdict

import numpy as np

from .audioio import samples_to_sec, to_mono


@dataclass
class Region:
    start: float
    end: float
    kind: str
    rms_db: float

    def to_dict(self) -> dict:
        return asdict(self)


def frame_rms(samples: np.ndarray, frame: int, hop: int) -> np.ndarray:
    mono = to_mono(samples)
    if mono.size < frame:
        return np.array([float(np.sqrt(np.mean(mono**2)))]) if mono.size else np.zeros(1)
    count = 1 + (mono.size - frame) // hop
    windowed = np.lib.stride_tricks.sliding_window_view(mono, frame)[::hop][:count]
    return np.sqrt(np.mean(windowed**2, axis=1))


def _db(value: float) -> float:
    return float(20.0 * np.log10(max(value, 1e-10)))


def detect_regions(
    samples: np.ndarray,
    sample_rate: int,
    frame_ms: float = 20.0,
    hop_ms: float = 5.0,
    gap_db: float | None = None,
    min_gap_ms: float = 60.0,
    merge_short_silence_ms: float = 100.0,
) -> tuple[list[Region], float]:
    """Split a take into alternating ``word`` and ``breath`` regions.

    A breath/gap region must stay below ``gap_db`` for at least ``min_gap_ms``.
    Hysteresis avoids chatter at region edges.
    """
    mono = to_mono(samples)
    frame = max(1, int(sample_rate * frame_ms / 1000.0))
    hop = max(1, int(sample_rate * hop_ms / 1000.0))
    rms = frame_rms(mono, frame, hop)
    level_db = 20.0 * np.log10(np.maximum(rms, 1e-10))
    if gap_db is None:
        noise_floor = float(np.percentile(level_db, 25))
        gap_db = noise_floor + 8.0
    quiet = level_db < gap_db

    min_gap_frames = max(1, int(round(min_gap_ms / hop_ms)))
    merge_frames = max(1, int(round(merge_short_silence_ms / hop_ms)))
    regions: list[Region] = []
    total_frames = quiet.size
    idx = 0
    while idx < total_frames:
        if quiet[idx]:
            end = idx + 1
            while end < total_frames and quiet[end]:
                end += 1
            if end - idx >= min_gap_frames:
                regions.append((idx, end, "breath"))
            else:
                regions.append((idx, end, "word"))
            idx = end
        else:
            end = idx + 1
            while end < total_frames and not quiet[end]:
                end += 1
            regions.append((idx, end, "word"))
            idx = end

    merged: list[list[int]] = []
    for start_frame, end_frame, kind in regions:
        if (
            kind == "breath"
            and end_frame - start_frame < merge_frames
            and merged
            and merged[-1][2] == "word"
        ):
            merged[-1][1] = end_frame
            merged[-1][2] = "word"
        elif merged and merged[-1][2] == kind:
            merged[-1][1] = end_frame
        else:
            merged.append([start_frame, end_frame, kind])

    collapsed: list[list[int]] = []
    for start_frame, end_frame, kind in merged:
        if collapsed and collapsed[-1][2] == kind:
            collapsed[-1][1] = end_frame
        else:
            collapsed.append([start_frame, end_frame, kind])
    merged = collapsed

    result: list[Region] = []
    for start_frame, end_frame, kind in merged:
        start_sample = start_frame * hop
        end_sample = min(mono.size, end_frame * hop)
        slice_ = mono[start_sample:end_sample]
        rms_value = float(np.sqrt(np.mean(slice_**2))) if slice_.size else 0.0
        result.append(
            Region(
                start=samples_to_sec(start_sample, sample_rate),
                end=samples_to_sec(end_sample, sample_rate),
                kind=kind,
                rms_db=_db(rms_value),
            )
        )
    return result, float(gap_db)


def word_regions(regions: list[Region]) -> list[Region]:
    return [region for region in regions if region.kind == "word"]


def breath_regions(regions: list[Region]) -> list[Region]:
    return [region for region in regions if region.kind == "breath"]


def nearest_zero_crossing(
    samples: np.ndarray, center: int, search_ms: float, sample_rate: int
) -> int:
    """Snap an edit sample to the closest zero crossing within a small window."""
    mono = to_mono(samples)
    radius = max(1, int(sample_rate * search_ms / 1000.0))
    lo = max(1, center - radius)
    hi = min(mono.size - 1, center + radius)
    window = mono[lo - 1 : hi + 1]
    crossings = np.where(np.signbit(window[:-1]) != np.signbit(window[1:]))[0]
    if crossings.size == 0:
        return int(np.clip(center, 1, mono.size - 1))
    absolute = crossings + lo
    return int(absolute[np.argmin(np.abs(absolute - center))])


def estimate_latency(
    reference: np.ndarray,
    candidate: np.ndarray,
    sample_rate: int,
    max_ms: float = 250.0,
) -> dict:
    """Estimate candidate-vs-reference delay via FFT cross-correlation.

    Positive ``lag_seconds`` means the candidate starts later than the
    reference. Only the voiced middle of the signals is correlated so that
    room tone and breath noise do not dominate the estimate.
    """
    ref = to_mono(reference)
    cand = to_mono(candidate)
    frame = max(1, int(sample_rate * 0.02))
    hop = max(1, int(sample_rate * 0.005))
    ref_env = frame_rms(ref, frame, hop)
    cand_env = frame_rms(cand, frame, hop)
    ref_env = ref_env - ref_env.mean()
    cand_env = cand_env - cand_env.mean()

    length = int(2 ** np.ceil(np.log2(max(ref_env.size, cand_env.size))))
    ref_pad = np.zeros(length)
    cand_pad = np.zeros(length)
    ref_pad[: ref_env.size] = ref_env
    cand_pad[: cand_env.size] = cand_env
    corr = np.fft.irfft(np.fft.rfft(cand_pad) * np.conj(np.fft.rfft(ref_pad)))
    max_lag = min(length - 1, int(sample_rate * max_ms / hop))
    lags = np.concatenate((np.arange(0, max_lag + 1), np.arange(length - max_lag, length)))
    values = corr[lags]
    best = int(lags[int(np.argmax(values))])
    lag_frames = best if best <= max_lag else best - length
    norm = np.sqrt(np.sum(cand_pad**2) * np.sum(ref_pad**2)) + 1e-12
    confidence = float(values.max() / norm)

    warning = None
    if confidence < 0.45:
        lag_frames = 0
        warning = (
            f"low confidence {confidence:.2f}; envelope similarity is weak, "
            "latency left at 0 — verify manually"
        )
    lag_samples = lag_frames * hop
    return {
        "lag_samples": int(lag_samples),
        "lag_seconds": lag_samples / sample_rate,
        "confidence": round(confidence, 4),
        "max_ms": max_ms,
        "method": "rms-envelope cross-correlation",
        "warning": warning,
    }


def analyze_take(
    name: str,
    samples: np.ndarray,
    sample_rate: int,
    gap_db: float | None = None,
) -> dict:
    regions, effective_gap_db = detect_regions(samples, sample_rate, gap_db=gap_db)
    return {
        "take": name,
        "sample_rate": sample_rate,
        "duration_seconds": round(samples_to_sec(to_mono(samples).size, sample_rate), 6),
        "gap_db_threshold": round(effective_gap_db, 2),
        "regions": [region.to_dict() for region in regions],
        "word_count": len(word_regions(regions)),
        "breath_count": len(breath_regions(regions)),
    }
