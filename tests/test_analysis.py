from __future__ import annotations

import numpy as np
import pytest

from comp_tool.audioio import load_wav

from comp_tool.analysis import (
    analyze_take,
    detect_regions,
    estimate_latency,
    nearest_zero_crossing,
)


def test_detect_regions_finds_silence_gaps(tone_takes, sample_rate):
    data, rate = load_wav(tone_takes[0])
    regions, threshold = detect_regions(data, rate, gap_db=-38.0, min_gap_ms=60.0)
    kinds = [region.kind for region in regions]
    assert kinds.count("breath") == 2
    assert kinds[0] == "word"
    assert threshold == -38.0


def test_analyze_take_counts_words_and_breaths(tone_takes, sample_rate):
    data, rate = load_wav(tone_takes[1])
    result = analyze_take("take_1", data, rate)
    assert result["word_count"] == 3
    assert result["breath_count"] == 2
    assert result["regions"][0]["start"] == 0.0


def test_nearest_zero_crossing_returns_close_sample(sample_rate):
    t = np.arange(sample_rate) / sample_rate
    tone = np.sin(2 * np.pi * 100 * t)
    center = int(0.01 * sample_rate) + 37
    snapped = nearest_zero_crossing(tone, center, 5.0, sample_rate)
    assert abs(snapped - center) <= int(0.005 * sample_rate)
    assert abs(tone[snapped]) < abs(tone[center])


def test_estimate_latency_detects_positive_delay(sample_rate):
    t = np.arange(sample_rate) / sample_rate
    reference = np.sin(2 * np.pi * 220 * t) * (
        np.sin(2 * np.pi * 3 * t) > -0.5
    )
    lag = int(0.02 * sample_rate)
    candidate = np.concatenate([np.zeros(lag), reference[:-lag]])
    result = estimate_latency(reference, candidate, sample_rate, max_ms=100.0)
    assert result["lag_samples"] == lag
    assert result["lag_seconds"] == pytest.approx(0.02, abs=1.0 / sample_rate)
