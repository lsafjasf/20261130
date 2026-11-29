"""Generate synthetic punch-in takes for the comping demo.

The fake line has five syllables separated by audible breath gaps. Each take
adds monitoring delay, room tone and a per-take flaw so that no single take is
usable for the whole line.
"""

from __future__ import annotations

from pathlib import Path

import numpy as np

from comp_tool.audioio import save_wav

SAMPLE_RATE = 48000
LINE = ["jin", "wan", "wo", "men", "zai"]
SYLLABLE_SECONDS = 0.34
GAP_SECONDS = 0.22
HEAD_SECONDS = 0.25

# (base Hz, glide Hz, amplitude) per syllable
VOICE = [
    (262.0, 1.12, 0.55),
    (294.0, 0.96, 0.52),
    (330.0, 1.08, 0.58),
    (349.0, 0.92, 0.50),
    (392.0, 1.05, 0.57),
]


def _syllable(base_hz: float, glide: float, amplitude: float, rng: np.random.Generator) -> np.ndarray:
    count = int(SAMPLE_RATE * SYLLABLE_SECONDS)
    t = np.arange(count) / SAMPLE_RATE
    phase = 2.0 * np.pi * base_hz * t + 2.0 * np.pi * 24.0 * (t**2) * (glide - 1.0)
    voice = np.sin(phase) + 0.35 * np.sin(2.0 * phase) + 0.15 * np.sin(3.0 * phase)
    attack = np.linspace(0.0, 1.0, int(0.03 * SAMPLE_RATE))
    release = np.linspace(1.0, 0.0, int(0.05 * SAMPLE_RATE))
    envelope = np.ones(count)
    envelope[: attack.size] = attack
    envelope[release.size :] *= 1.0
    envelope[-release.size :] = release
    shimmer = 1.0 + 0.02 * np.sin(2.0 * np.pi * 5.5 * t)
    return voice * envelope * shimmer * amplitude


def _breath(rng: np.random.Generator, seconds: float, level: float) -> np.ndarray:
    count = int(SAMPLE_RATE * seconds)
    noise = rng.normal(0.0, 1.0, count)
    kernel = np.ones(40) / 40.0
    filtered = np.convolve(noise, kernel, mode="same")
    envelope = np.hanning(count) + 0.2
    return filtered * envelope * level


def build_take(
    name: str,
    latency_seconds: float,
    noise_floor: float,
    flaw: tuple[int, float] | None,
    rng: np.random.Generator,
) -> tuple[np.ndarray, int]:
    pieces: list[np.ndarray] = []
    pieces.append(np.zeros(int(SAMPLE_RATE * HEAD_SECONDS)))
    for index, syllable in enumerate(LINE):
        base_hz, glide, amplitude = VOICE[index]
        jitter = 1.0 + rng.uniform(-0.025, 0.025)
        voice = _syllable(base_hz * jitter, glide, amplitude, rng)
        if flaw and flaw[0] == index:
            voice *= flaw[1]
        pieces.append(voice)
        if index < len(LINE) - 1:
            pieces.append(_breath(rng, GAP_SECONDS, level=0.05 + rng.uniform(0.0, 0.02)))
    line_audio = np.concatenate(pieces)
    delayed = np.zeros(int((HEAD_SECONDS + latency_seconds) * SAMPLE_RATE) + line_audio.size)
    offset = int(latency_seconds * SAMPLE_RATE)
    delayed[offset : offset + line_audio.size] = line_audio
    room_tone = rng.normal(0.0, noise_floor, delayed.size)
    return delayed + room_tone, SAMPLE_RATE


def main(out_dir: str) -> None:
    out = Path(out_dir)
    out.mkdir(parents=True, exist_ok=True)
    specs = [
        ("take_a.wav", 0.000, 0.004, None),
        ("take_b.wav", 0.018, 0.005, (2, 0.35)),  # word 3 nearly collapses
        ("take_c.wav", 0.031, 0.006, (4, 0.30)),  # word 5 clipped/weak
    ]
    for index, (filename, latency, noise, flaw) in enumerate(specs):
        rng = np.random.default_rng(20261130 + index)
        audio, rate = build_take(filename, latency, noise, flaw, rng)
        save_wav(out / filename, audio, rate)
        print(f"wrote {out / filename} ({audio.size / rate:.3f}s, latency {latency * 1000:.0f} ms)")


if __name__ == "__main__":
    main("demo/takes")
