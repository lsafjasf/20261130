"""真实接收端数据接入适配器。

把单通道混合 wav 与已知的导频/控制频点打包成 pipeline 所需的 scene 字典，
无需合成模块即可对真实录音运行三线索重构。

用法：
    python3 src/real_input.py data/mix.wav --out output_real \
        --pilot-a 3800 --pilot-b 4200 \
        --ctrl0 7200 --ctrl1 7800
"""
from __future__ import annotations

import argparse
import os
import wave

import numpy as np

from reconstruct import pipeline


def read_wav_mono(path: str) -> tuple[np.ndarray, int]:
    with wave.open(path, "rb") as wf:
        sr = wf.getframerate()
        n = wf.getnframes()
        raw = wf.readframes(n)
        width = wf.getsampwidth()
        if width == 2:
            x = np.frombuffer(raw, dtype="<i2").astype(np.float32) / 32768.0
        elif width == 4:
            x = np.frombuffer(raw, dtype="<i4").astype(np.float32) / 2147483648.0
        else:
            raise ValueError(f"暂不支持 sampwidth={width}，请先转 16/32-bit PCM")
        if wf.getnchannels() > 1:
            x = x.reshape(-1, wf.getnchannels()).mean(axis=1)
    return x, sr


class _Params:
    def __init__(self, sr, frame, hop, pilot_a, pilot_b, ctrl0, ctrl1):
        self.sr = sr
        self.frame = frame
        self.hop = hop
        self.pilot_a = pilot_a
        self.pilot_b = pilot_b
        self.ctrl_freq_0 = ctrl0
        self.ctrl_freq_1 = ctrl1


def build_scene_from_wav(path, pilot_a, pilot_b, ctrl0, ctrl1,
                         frame=512, hop=256) -> dict:
    mix, sr = read_wav_mono(path)
    n = len(mix)
    n_frames = 1 + (n - frame) // hop
    return {
        "params": _Params(sr, frame, hop, pilot_a, pilot_b, ctrl0, ctrl1),
        "sr": sr,
        "n_samples": n,
        "n_frames": n_frames,
        "mixture": mix,
        "transmitter_id": {"A": "SAME-ID", "B": "SAME-ID"},
    }


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("wav")
    ap.add_argument("--out", required=True)
    ap.add_argument("--pilot-a", type=float, required=True)
    ap.add_argument("--pilot-b", type=float, required=True)
    ap.add_argument("--ctrl0", type=float, required=True)
    ap.add_argument("--ctrl1", type=float, required=True)
    args = ap.parse_args()
    os.makedirs(args.out, exist_ok=True)
    scene = build_scene_from_wav(
        args.wav, args.pilot_a, args.pilot_b, args.ctrl0, args.ctrl1
    )
    result = pipeline(scene, out_dir=args.out)
    print("regime counts:", result["report"]["regime_counts"])
    print("failed intervals:", len(result["report"]["failed_intervals"]))
    print("输出目录:", args.out)


if __name__ == "__main__":
    main()
