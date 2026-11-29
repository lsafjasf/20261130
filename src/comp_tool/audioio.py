"""WAV I/O and time/sample conversion helpers."""

from __future__ import annotations

from pathlib import Path

import numpy as np
import soundfile as sf


def load_wav(path: str | Path) -> tuple[np.ndarray, int]:
    """Load an audio file as float64, shape (frames,) mono or (frames, ch)."""
    data, sample_rate = sf.read(str(path), always_2d=True, dtype="float64")
    if data.shape[1] == 1:
        return data[:, 0].copy(), sample_rate
    return data, sample_rate


def to_mono(data: np.ndarray) -> np.ndarray:
    if data.ndim == 1:
        return data
    return data.mean(axis=1)


def save_wav(path: str | Path, data: np.ndarray, sample_rate: int) -> None:
    path = Path(path)
    path.parent.mkdir(parents=True, exist_ok=True)
    peak = float(np.max(np.abs(data))) if data.size else 0.0
    if peak > 0.999:
        data = data * (0.999 / peak)
    sf.write(str(path), data, sample_rate, subtype="PCM_24")


def sec_to_samples(seconds: float, sample_rate: int) -> int:
    return int(round(seconds * sample_rate))


def samples_to_sec(samples: int, sample_rate: int) -> float:
    return samples / sample_rate


def peak_amplitude(data: np.ndarray) -> float:
    return float(np.max(np.abs(data))) if data.size else 0.0
