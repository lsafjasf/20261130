"""独立导频提取与占用检测。

每支发射机的导频频率独立且稳定，在混合谱上表现为两条窄带峰。
逐帧测量两条导频的窄带能量，得到：
- 帧级占用（哪支话筒开机/在讲）；
- 归一化软能量，作为重叠区软掩膜的先验。
"""
from __future__ import annotations

import numpy as np

from decode_pairing import frame_signal


def _tone_band_energy(frames: np.ndarray, freq: float, sr: int, half_band: int = 2) -> np.ndarray:
    spec = np.fft.rfft(frames, axis=1)
    freqs = np.fft.rfftfreq(frames.shape[1], 1 / sr)
    idx = int(np.argmin(np.abs(freqs - freq)))
    band = np.arange(max(0, idx - half_band), idx + half_band + 1)
    power = (np.abs(spec[:, band]) ** 2).sum(axis=1)
    return power.astype(np.float32)


def pilot_observations(
    mixture: np.ndarray,
    sr: int,
    frame: int,
    hop: int,
    pilot_freqs: dict,
) -> dict:
    frames = frame_signal(mixture, frame, hop)
    raw = {k: _tone_band_energy(frames, f, sr) for k, f in pilot_freqs.items()}
    active = {}
    soft = {}
    for k, v in raw.items():
        log_v = 10 * np.log10(np.maximum(v, 1e-12))
        # 导频在/不在呈双峰分布；Otsu 在对数能量上自动找类间方差最大的分界，
        # 再叠加 3 dB 裕量，抑制语音谐波在静默帧的窄带泄漏。
        threshold_db = _otsu_threshold(log_v) + 3.0
        floor_db = float(np.quantile(log_v, 0.05))
        hi_db = float(np.quantile(log_v, 0.95))
        active[k] = log_v > threshold_db
        soft[k] = np.clip(
            (log_v - floor_db) / max(hi_db - floor_db, 1e-6), 0.0, 1.0
        ).astype(np.float32)
    floor = {k: 10 ** (np.quantile(10 * np.log10(np.maximum(v, 1e-12)), 0.05) / 10)
             for k, v in raw.items()}
    return {"raw": raw, "floor": floor, "active": active, "soft": soft}


def _otsu_threshold(log_energy: np.ndarray, bins: int = 64) -> float:
    hist, edges = np.histogram(log_energy, bins=bins)
    p = hist / max(hist.sum(), 1)
    centers = 0.5 * (edges[:-1] + edges[1:])
    w0 = np.cumsum(p)
    w1 = np.cumsum(p[::-1])[::-1]
    mu0 = np.cumsum(p * centers) / np.maximum(w0, 1e-12)
    mu1 = (np.cumsum((p * centers)[::-1]) / np.maximum(w1[::-1], 1e-12))[::-1]
    between = w0[:-1] * w1[1:] * (mu0[:-1] - mu1[1:]) ** 2
    return float(centers[int(np.argmax(between))])
