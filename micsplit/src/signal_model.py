"""合成同 ID 双发射机混合信号，用于演示与算法自检。

真实场景中本模块由接收端导出的数据替换；保留同样的字段约定即可对接后续流水线。

生成内容：
- 两路"对白"：由基频 + 共振峰滤波 + 幅度包络构成的类语音信号，两位说话人
  基频/共振峰不同，模拟音色差异；
- 两路独立导频：固定频率、随各自话筒按键/占用而存在的正弦；
- 配对码控制流：每帧在控制子带用 OOK 发送 1 bit，两支话筒码不同；
- 混合通道：对白 + 导频 + 控制子带 + 底噪，发射机 ID 相同（演示冲突根源）。
"""
from __future__ import annotations

from dataclasses import dataclass
import numpy as np


SR = 16000
FRAME = 512
HOP = 256
DURATION = 6.0


@dataclass
class SimParams:
    sr: int = SR
    frame: int = FRAME
    hop: int = HOP
    duration: float = DURATION
    pilot_a: float = 3800.0
    pilot_b: float = 4200.0
    ctrl_freq_0: float = 7200.0
    ctrl_freq_1: float = 7800.0
    f0_a: float = 120.0
    f0_b: float = 210.0
    seed: int = 20261130


def _formant_filter(rng, n_formants: int = 4) -> tuple[np.ndarray, np.ndarray]:
    """返回共振峰中心频率与带宽，两位说话人各自采样一次。"""
    centers = rng.uniform(700, 4000, size=n_formants)
    bw = rng.uniform(80, 220, size=n_formants)
    return np.sort(centers), bw


def _speech_utterance(
    rng: np.random.Generator,
    n_samples: int,
    f0: float,
    formants: tuple[np.ndarray, np.ndarray],
    active: np.ndarray,
    sr: int,
) -> np.ndarray:
    """生成类语音：声门脉冲串经共振峰叠加，再按占用/包络调幅。"""
    t = np.arange(n_samples) / sr
    phase = 2 * np.pi * f0 * t
    source = np.sign(np.sin(phase)) * 0.5
    sig = np.zeros(n_samples)
    centers, bws = formants
    freqs = np.fft.rfftfreq(n_samples, 1 / sr)
    spec = np.fft.rfft(source)
    envelope = np.zeros_like(freqs)
    for fc, bw in zip(centers, bws):
        envelope += np.exp(-0.5 * ((freqs - fc) / bw) ** 2)
    voiced = np.fft.irfft(spec * envelope, n=n_samples)
    # 抖动基频，让音色短时平稳但非完全周期，更接近真实语音。
    jitter = 1.0 + 0.01 * np.sin(2 * np.pi * 4.7 * t)
    voiced = voiced * jitter
    # 音节级幅度包络：3-6 Hz 的起伏，乘到样本级占用掩码上。
    syl = 0.6 + 0.4 * np.clip(np.sin(2 * np.pi * rng.uniform(3, 6) * t), 0, 1)
    gain = active * syl
    sig = voiced * gain
    sig /= max(np.max(np.abs(sig)), 1e-9)
    return sig.astype(np.float32)


def _sample_activity(rng: np.random.Generator, n_frames: int) -> np.ndarray:
    """随机生成若干说话区间（帧级布尔），制造单讲与双讲。"""
    active = np.zeros(n_frames, dtype=bool)
    cursor = rng.integers(0, max(2, n_frames // 10))
    while cursor < n_frames:
        length = int(rng.integers(n_frames // 12, n_frames // 5))
        end = min(n_frames, cursor + length)
        active[cursor:end] = True
        cursor = end + int(rng.integers(n_frames // 14, n_frames // 7))
    return active


def _frame_to_sample(active_frames: np.ndarray, n_samples: int, hop: int) -> np.ndarray:
    active = np.zeros(n_samples, dtype=np.float32)
    for i, on in enumerate(active_frames):
        if on:
            active[i * hop : min(n_samples, i * hop + hop)] = 1.0
    return active


def build_scene(p: SimParams | None = None) -> dict:
    p = p or SimParams()
    rng = np.random.default_rng(p.seed)
    n = int(p.sr * p.duration)
    n_frames = 1 + (n - p.frame) // p.hop

    act_a_f = _sample_activity(rng, n_frames)
    act_b_f = _sample_activity(rng, n_frames)
    act_a = _frame_to_sample(act_a_f, n, p.hop)
    act_b = _frame_to_sample(act_b_f, n, p.hop)

    form_a = _formant_filter(rng)
    form_b = _formant_filter(rng)
    speech_a = _speech_utterance(rng, n, p.f0_a, form_a, act_a, p.sr)
    speech_b = _speech_utterance(rng, n, p.f0_b, form_b, act_b, p.sr)

    tt = np.arange(n) / p.sr
    pilot_a = 0.04 * np.sin(2 * np.pi * p.pilot_a * tt) * act_a
    pilot_b = 0.04 * np.sin(2 * np.pi * p.pilot_b * tt) * act_b

    # 配对码：A=0、B=1，每帧在控制子带用 FSK 发送一个 bit
    # （bit0/bit1 各占一个控制频点，都带载波能量，与静默可区分）；
    # 双讲帧两个配对码同帧碰撞，标记为 2，交给融合层降权。
    code_bit = np.zeros(n_frames, dtype=np.int32)
    ctrl = np.zeros(n, dtype=np.float32)
    for i in range(n_frames):
        present_a, present_b = bool(act_a_f[i]), bool(act_b_f[i])
        if present_a and present_b:
            code_bit[i] = 2
        elif present_a:
            code_bit[i] = 0
        elif present_b:
            code_bit[i] = 1
        else:
            code_bit[i] = -1
        if present_a or present_b:
            s, e = i * p.hop, min(n, i * p.hop + p.hop)
            if present_a:
                ctrl[s:e] += 0.05 * np.sin(2 * np.pi * p.ctrl_freq_0 * tt[s:e])
            if present_b:
                ctrl[s:e] += 0.05 * np.sin(2 * np.pi * p.ctrl_freq_1 * tt[s:e])

    noise = 0.01 * rng.standard_normal(n).astype(np.float32)
    mixture = (speech_a + speech_b + pilot_a + pilot_b + ctrl + noise).astype(np.float32)
    mixture /= max(np.max(np.abs(mixture)), 1e-9)

    return {
        "params": p,
        "sr": p.sr,
        "n_samples": n,
        "n_frames": n_frames,
        "mixture": mixture,
        "speech": {"A": speech_a, "B": speech_b},
        "pilots": {"A": pilot_a.astype(np.float32), "B": pilot_b.astype(np.float32)},
        "activity_frames": {"A": act_a_f, "B": act_b_f},
        "pairing_code_frames": code_bit,
        "transmitter_id": {"A": "ID-7777", "B": "ID-7777"},
        "pairing_secret": {"A": 0, "B": 1},
    }
