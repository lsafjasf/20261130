"""音色连续性建模。

对每帧提取对数滤波器组能量（模拟 MFCC 的频谱包络描述），
先用"仅单支导频活跃"的高置信帧初始化两个音色质心，
再用带温度的软分配把全部帧关联到 A/B，体现说话过程中的音色连续性。
"""
from __future__ import annotations

import numpy as np

from decode_pairing import frame_signal


def _filterbank(n_bins: int, sr: int, n_filter: int, n_mels: int = 12) -> np.ndarray:
    freqs = np.fft.rfftfreq(2 * (n_bins - 1), 1 / sr)
    hz_min, hz_max = 80.0, min(sr / 2 * 0.9, 7000.0)
    mel = lambda f: 2595 * np.log10(1 + f / 700.0)
    inv = lambda m: 700 * (10 ** (m / 2595) - 1)
    points = np.linspace(mel(hz_min), mel(hz_max), n_mels + 2)
    fb = np.zeros((n_mels, len(freqs)), dtype=np.float32)
    for m in range(n_mels):
        left, center, right = inv(points[m]), inv(points[m + 1]), inv(points[m + 2])
        for j, f in enumerate(freqs):
            if left <= f <= right:
                fb[m, j] = (f - left) / (center - left) if f < center else (right - f) / (right - center)
    return fb


def timbre_features(mixture: np.ndarray, sr: int, frame: int, hop: int) -> tuple[np.ndarray, np.ndarray]:
    frames = frame_signal(mixture, frame, hop)
    power = np.abs(np.fft.rfft(frames, axis=1)) ** 2
    fb = _filterbank(power.shape[1], sr, frame)
    mel_e = np.maximum(power @ fb.T, 1e-10)
    feats = np.log(mel_e).astype(np.float32)
    # 帧能量用于静默判断。
    frame_rms = np.sqrt((frames ** 2).mean(axis=1) + 1e-12)
    return feats, frame_rms.astype(np.float32)


def soft_timbre_assignment(
    feats: np.ndarray,
    rms: np.ndarray,
    seed_active: dict,
    temperature: float = 1.0,
) -> tuple[np.ndarray, np.ndarray]:
    """返回 A 的后验概率（B=1-A）与质心。"""
    n_frames = len(feats)
    only_a = seed_active["A"] & ~seed_active["B"]
    only_b = seed_active["B"] & ~seed_active["A"]
    voiced = rms > np.quantile(rms, 0.35)

    def centroid(mask: np.ndarray) -> np.ndarray:
        idx = np.where(mask & voiced)[0]
        if len(idx) < 3:
            idx = np.where(mask)[0]
        return feats[idx].mean(axis=0) if len(idx) else feats.mean(axis=0)

    centroid_a = centroid(only_a)
    centroid_b = centroid(only_b)

    dist_a = np.linalg.norm(feats - centroid_a, axis=1)
    dist_b = np.linalg.norm(feats - centroid_b, axis=1)
    # 软最大化：距离越近后验越高；静默帧后验压向 0.5（不提供信息）。
    logit = (dist_b - dist_a) / temperature
    post_a = 1.0 / (1.0 + np.exp(-np.clip(logit, -30, 30)))
    post_a = np.where(voiced, post_a, 0.5).astype(np.float32)
    return post_a, np.vstack([centroid_a, centroid_b])
