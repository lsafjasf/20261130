"""配对码解码（FSK 双音）。

接收端虽然按相同 ID 混流，但握手/控制子带仍携带两支话筒各自的配对码：
话筒 A 的码 bit=0 对应控制频点 f0，话筒 B 的码 bit=1 对应 f1。
逐帧测量两个控制频点的窄带能量：
- 仅 f0 有能量 -> bit 0（A）；仅 f1 有能量 -> bit 1（B）；
- 两频点同时有能量 -> bit 2（双讲碰撞，置信度降低但不丢弃）；
- 都无能量 -> bit -1（静默）。
"""
from __future__ import annotations

import numpy as np


def frame_signal(x: np.ndarray, frame: int, hop: int) -> np.ndarray:
    n_frames = 1 + (len(x) - frame) // hop
    w = 0.5 - 0.5 * np.cos(2 * np.pi * np.arange(frame) / max(1, frame - 1))
    out = np.empty((n_frames, frame), dtype=np.float32)
    for i in range(n_frames):
        out[i] = x[i * hop : i * hop + frame] * w
    return out


def decode_pairing_code(
    mixture: np.ndarray,
    sr: int,
    frame: int,
    hop: int,
    ctrl_freqs: dict,
    energy_threshold: float | None = None,
) -> dict:
    """返回每帧配对码 bit（0/1/2 碰撞/-1 静默）与置信度。"""
    frames = frame_signal(mixture, frame, hop)
    spec = np.abs(np.fft.rfft(frames, axis=1))
    freqs = np.fft.rfftfreq(frame, 1 / sr)

    def tone_energy(freq: float) -> np.ndarray:
        idx = int(np.argmin(np.abs(freqs - freq)))
        band = np.arange(max(0, idx - 1), idx + 2)
        return (spec[:, band] ** 2).sum(axis=1).astype(np.float32)

    e0 = tone_energy(ctrl_freqs[0])
    e1 = tone_energy(ctrl_freqs[1])
    energies = np.maximum(e0, e1)
    # 静默/载波双峰，用 Otsu 在对数域自适应定阈。
    if energy_threshold is None:
        log_e = 10 * np.log10(np.maximum(energies, 1e-12))
        energy_threshold = 10 ** (_otsu(log_e) / 10)
    present = energies > max(energy_threshold, 1e-12)
    on0 = e0 > energy_threshold
    on1 = e1 > energy_threshold

    bits = np.full(len(frames), -1, dtype=np.int32)
    confidence = np.zeros(len(frames), dtype=np.float32)
    for i in range(len(frames)):
        if not present[i]:
            continue
        if on0[i] and on1[i]:
            bits[i] = 2  # 双讲碰撞：两个配对码同帧
            # 两音越均衡越难分，置信度受限。
            balance = abs(e0[i] - e1[i]) / max(e0[i] + e1[i], 1e-12)
            confidence[i] = float(np.clip(0.4 + 0.4 * balance, 0.4, 0.8))
        elif on0[i]:
            bits[i] = 0
            confidence[i] = float(np.clip(e0[i] / max(e1[i], 1e-12) / 20, 0.5, 1.0))
        else:
            bits[i] = 1
            confidence[i] = float(np.clip(e1[i] / max(e0[i], 1e-12) / 20, 0.5, 1.0))
    return {
        "bits": bits,
        "confidence": confidence,
        "energies": energies.astype(np.float32),
        "energy_0": e0,
        "energy_1": e1,
        "threshold": float(energy_threshold),
    }


def _otsu(log_energy: np.ndarray, bins: int = 64) -> float:
    hist, edges = np.histogram(log_energy, bins=bins)
    p = hist / max(hist.sum(), 1)
    centers = 0.5 * (edges[:-1] + edges[1:])
    w0 = np.cumsum(p)
    w1 = np.cumsum(p[::-1])[::-1]
    mu0 = np.cumsum(p * centers) / np.maximum(w0, 1e-12)
    mu1 = (np.cumsum((p * centers)[::-1]) / np.maximum(w1[::-1], 1e-12))[::-1]
    between = w0[:-1] * w1[1:] * (mu0[:-1] - mu1[1:]) ** 2
    return float(centers[int(np.argmax(between))])
