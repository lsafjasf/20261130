from __future__ import annotations

import sys
from pathlib import Path

import numpy as np
import pytest

SRC = Path(__file__).resolve().parents[1] / "src"
sys.path.insert(0, str(SRC))

from comp_tool.audioio import save_wav  # noqa: E402


@pytest.fixture
def sample_rate() -> int:
    return 48000


@pytest.fixture
def tone_takes(tmp_path: Path, sample_rate: int) -> list[Path]:
    rng = np.random.default_rng(7)
    paths = []
    for index in range(3):
        duration = 2.0
        t = np.arange(int(duration * sample_rate)) / sample_rate
        tone = 0.5 * np.sin(2 * np.pi * (300 + 20 * index) * t)
        gate = np.ones_like(t)
        gate[int(0.6 * sample_rate) : int(0.9 * sample_rate)] = 0.0
        gate[int(1.3 * sample_rate) : int(1.6 * sample_rate)] = 0.0
        noise = rng.normal(0.0, 0.004, t.size)
        save_wav(tmp_path / f"take_{index}.wav", tone * gate + noise, sample_rate)
        paths.append(tmp_path / f"take_{index}.wav")
    return paths
