"""三线索融合、软掩膜重构、失败区间判定与重新分配建议。"""
from __future__ import annotations

from dataclasses import dataclass, asdict
import json

import numpy as np

from decode_pairing import decode_pairing_code, frame_signal
from pilot import pilot_observations
from timbre import timbre_features, soft_timbre_assignment


@dataclass
class FrameRecord:
    frame: int
    t_start: float
    t_end: float
    regime: str          # solo_A / solo_B / overlap / silence / failed
    confidence: float
    mask_a: float
    mask_b: float
    pairing_bit: int
    reason: str


def _pairing_posterior(bits: np.ndarray, conf: np.ndarray) -> np.ndarray:
    """配对码给出的 A 后验：bit0 -> A，bit1 -> B，碰撞/静默 -> 0.5（不提供方向）。"""
    post = np.full(len(bits), 0.5, dtype=np.float32)
    for i, b in enumerate(bits):
        if b == 0:
            # 置信度 1 -> 完全偏 A(1.0)；置信度 0 -> 无信息(0.5)
            post[i] = 0.5 + 0.5 * conf[i]
        elif b == 1:
            # 置信度 1 -> 完全偏 B(0.0)；置信度 0 -> 无信息(0.5)
            post[i] = 0.5 - 0.5 * conf[i]
        # b == 2（双讲碰撞）或 -1（静默）：保持 0.5
    return post


def _runs(flag: np.ndarray) -> list[tuple[int, int]]:
    out, start = [], None
    for i, v in enumerate(flag):
        if v and start is None:
            start = i
        elif not v and start is not None:
            out.append((start, i - 1))
            start = None
    if start is not None:
        out.append((start, len(flag) - 1))
    return out


def pipeline(scene: dict, out_dir: str, ctrl_freqs: dict | None = None) -> dict:
    sr = scene["sr"]
    p = scene["params"]
    frame, hop = p.frame, p.hop
    mix = scene["mixture"]
    n_frames = scene["n_frames"]

    ctrl_freqs = ctrl_freqs or {0: p.ctrl_freq_0, 1: p.ctrl_freq_1}
    pairing = decode_pairing_code(mix, sr, frame, hop, ctrl_freqs)
    pilots = pilot_observations(
        mix, sr, frame, hop,
        {"A": p.pilot_a, "B": p.pilot_b},
    )
    feats, rms = timbre_features(mix, sr, frame, hop)
    post_timbre_a, centroids = soft_timbre_assignment(feats, rms, pilots["active"])
    post_pair_a = _pairing_posterior(pairing["bits"], pairing["confidence"])

    soft_a, soft_b = pilots["soft"]["A"], pilots["soft"]["B"]
    pilot_sum = np.maximum(soft_a + soft_b, 1e-6)
    post_pilot_a = soft_a / pilot_sum

    # 权重随线索自身可靠性变化：配对码置信度、导频占用强度、音色先验。
    w_pair = pairing["confidence"]
    w_pilot = np.clip((soft_a + soft_b) / 2, 0, 1)
    w_timbre = np.ones(n_frames, dtype=np.float32) * 0.7
    w_sum = np.maximum(w_pair + w_pilot + w_timbre, 1e-6)
    fused_a = (
        post_pair_a * w_pair + post_pilot_a * w_pilot + post_timbre_a * w_timbre
    ) / w_sum

    act_a, act_b = pilots["active"]["A"], pilots["active"]["B"]
    silence = (~act_a) & (~act_b) & (rms < np.quantile(rms, 0.3))
    overlap = act_a & act_b
    solo_a = act_a & ~act_b
    solo_b = act_b & ~act_a

    # 失败判定（保守）：双讲本身后验贴近 0.5 属正常，不算失败。
    # 仅当配对码与音色两个独立线索方向相反、且各自都有较高置信度时才判冲突；
    # 或三条线索全部低信息量（配对静默、导频软能量弱、音色后验趋中）。
    pair_confident = pairing["confidence"] > 0.55
    timbre_confident = np.abs(post_timbre_a - 0.5) > 0.25
    hard_disagree = pair_confident & timbre_confident & (
        ((post_pair_a > 0.6) & (post_timbre_a < 0.4))
        | ((post_pair_a < 0.4) & (post_timbre_a > 0.6))
    )
    all_weak = (
        overlap
        & (pairing["bits"] == -1)
        & (w_pilot < 0.25)
        & (np.abs(post_timbre_a - 0.5) < 0.08)
    )
    failed = (hard_disagree | all_weak) & ~silence

    # 频点级软比例掩膜：用单讲帧平均功率谱建立两人的频谱模板，
    # 重叠区按融合后验比例缩放模板后归一化，每个频点都软分配、不硬选边。
    frames = frame_signal(mix, frame, hop)
    spec = np.fft.rfft(frames, axis=1)
    n_bins = spec.shape[1]
    power = np.abs(spec) ** 2
    share = np.clip(fused_a, 0.05, 0.95).astype(np.float32)
    tpl_a = power[solo_a].mean(axis=0) if solo_a.any() else power.mean(axis=0)
    tpl_b = power[solo_b].mean(axis=0) if solo_b.any() else power.mean(axis=0)
    tpl_a = np.maximum(tpl_a, 1e-10)
    tpl_b = np.maximum(tpl_b, 1e-10)
    est_power_a = share[:, None] * tpl_a[None, :]
    est_power_b = (1.0 - share)[:, None] * tpl_b[None, :]
    band_mask_a = est_power_a / np.maximum(est_power_a + est_power_b, 1e-12)
    band_mask_b = 1.0 - band_mask_a

    mask_a = np.clip(fused_a, 0.02, 0.98).astype(np.float32)
    mask_b = 1.0 - mask_a
    mask_a[solo_a] = 1.0
    mask_b[solo_a] = 0.0
    mask_a[solo_b] = 0.0
    mask_b[solo_b] = 1.0
    mask_a[silence] = mask_b[silence] = 0.0
    # 失败帧不强行分配：保留混合内容到两路并降权，等待人工/二次采集。
    mask_a[failed] = mask_b[failed] = 0.5
    band_mask_a = band_mask_a.astype(np.float32)
    band_mask_b = band_mask_b.astype(np.float32)
    band_mask_a[solo_a] = 1.0
    band_mask_b[solo_a] = 0.0
    band_mask_a[solo_b] = 0.0
    band_mask_b[solo_b] = 1.0
    band_mask_a[silence] = band_mask_b[silence] = 0.0
    band_mask_a[failed] = band_mask_b[failed] = 0.5

    est_spec_a = spec * band_mask_a
    est_spec_b = spec * band_mask_b
    est_a = _istft(est_spec_a, frame, hop, len(mix))
    est_b = _istft(est_spec_b, frame, hop, len(mix))
    # 交叉淡入淡出已由重叠 50% 窗 + OLA 天然实现；强制一致性。
    residual = mix - (est_a + est_b)
    est_a += residual * 0.5
    est_b += residual * 0.5

    records = _build_records(
        n_frames, hop, sr, solo_a, solo_b, overlap, silence, failed,
        mask_a, mask_b, pairing, fused_a, hard_disagree, all_weak,
    )
    report = _build_report(records, n_frames, hop, sr, scene)
    _write_outputs(out_dir, sr, est_a, est_b, records, report, centroids)
    return {
        "est": {"A": est_a, "B": est_b},
        "masks": {"A": mask_a, "B": mask_b},
        "records": records,
        "report": report,
    }


def _istft(spec: np.ndarray, frame: int, hop: int, n_samples: int) -> np.ndarray:
    w = 0.5 - 0.5 * np.cos(2 * np.pi * np.arange(frame) / max(1, frame - 1))
    frames = np.fft.irfft(spec, n=frame, axis=1) * w
    out = np.zeros(n_samples, dtype=np.float32)
    norm = np.zeros(n_samples, dtype=np.float32)
    for i in range(len(frames)):
        s = i * hop
        e = min(n_samples, s + frame)
        out[s:e] += frames[i, : e - s]
        norm[s:e] += w[: e - s] ** 2
    return (out / np.maximum(norm, 1e-8)).astype(np.float32)


def _build_records(n_frames, hop, sr, solo_a, solo_b, overlap, silence, failed,
                   mask_a, mask_b, pairing, fused_a, hard_disagree, all_weak) -> list[FrameRecord]:
    records = []
    for i in range(n_frames):
        if silence[i]:
            regime, reason = "silence", "no pilot and low energy"
        elif failed[i]:
            regime = "failed"
            reason = "pairing/timbre hard conflict" if hard_disagree[i] else "all cues weak"
        elif solo_a[i]:
            regime, reason = "solo_A", "pilot A only"
        elif solo_b[i]:
            regime, reason = "solo_B", "pilot B only"
        else:
            regime, reason = "overlap", "soft mask, no hard pick"
        t0, t1 = i * hop / sr, (i * hop + hop) / sr
        conf = float(abs(fused_a[i] - 0.5) * 2)
        records.append(FrameRecord(
            frame=i, t_start=round(t0, 4), t_end=round(t1, 4),
            regime=regime, confidence=round(conf, 3),
            mask_a=round(float(mask_a[i]), 3), mask_b=round(float(mask_b[i]), 3),
            pairing_bit=int(pairing["bits"][i]), reason=reason,
        ))
    return records


def _build_report(records, n_frames, hop, sr, scene) -> dict:
    regimes = {}
    for r in records:
        regimes.setdefault(r.regime, []).append(r.frame)

    def spans(frames_idx):
        return [
            {"t_start": round(a * hop / sr, 3), "t_end": round((b + 1) * hop / sr, 3),
             "frames": [int(a), int(b)]}
            for a, b in _runs(np.isin(np.arange(n_frames), frames_idx))
        ]

    failed_frames = [r.frame for r in records if r.regime == "failed"]
    overlap_frames = [r.frame for r in records if r.regime == "overlap"]
    suggestions = []
    for span in spans(failed_frames):
        suggestions.append({
            "interval": span,
            "action": "保持 0.5/0.5 软分配并人工审听；若现场可补采，"
                      "对该时段两支话筒分别录制独立参考轨后重跑融合。",
        })
    for span in spans(overlap_frames):
        suggestions.append({
            "interval": span,
            "action": "重叠双讲：沿用导频+音色软掩膜，禁止整帧硬选；"
                      "若后验持续贴近 0.5，升级为失败区间处理。",
        })
    suggestions.append({
        "interval": None,
        "action": "设备侧：为两支发射机分配不同 ID 并重新配对，"
                  "配对码分隙发送避免碰撞，导频频差保持 ≥ 300 Hz。",
    })
    return {
        "duration_s": round(n_frames * hop / sr, 3),
        "frame_hop_s": round(hop / sr, 5),
        "regime_counts": {k: len(v) for k, v in regimes.items()},
        "failed_intervals": spans(failed_frames),
        "overlap_intervals": spans(overlap_frames),
        "reassignment_suggestions": suggestions,
        "transmitter_ids": scene["transmitter_id"],
    }


def _write_outputs(out_dir, sr, est_a, est_b, records, report, centroids) -> None:
    import wave

    def save_wav(path, x):
        x16 = np.clip(x, -1, 1)
        pcm = (x16 * 32767).astype("<i2").tobytes()
        with wave.open(path, "wb") as wf:
            wf.setnchannels(1)
            wf.setsampwidth(2)
            wf.setframerate(sr)
            wf.writeframes(pcm)

    save_wav(f"{out_dir}/mic_A_reconstructed.wav", est_a)
    save_wav(f"{out_dir}/mic_B_reconstructed.wav", est_b)
    with open(f"{out_dir}/frame_assignment.jsonl", "w", encoding="utf-8") as f:
        for r in records:
            f.write(json.dumps(asdict(r), ensure_ascii=False) + "\n")
    with open(f"{out_dir}/report.json", "w", encoding="utf-8") as f:
        json.dump(report, f, ensure_ascii=False, indent=2)
    np.save(f"{out_dir}/timbre_centroids.npy", centroids)
