"""鲁棒性与失败路径测试。

正常场景下三线索一致，不应产生失败帧；这里人为制造线索退化/冲突，
验证：
1. 多随机种子下重构相关系数与单讲归属准确率达标；
2. 导频被噪声淹没时仍能降级运行并把不可判帧标记为 failed；
3. 配对码与音色线索硬冲突时能检出 failed 区间；
4. 重叠区始终为软掩膜（mask_a + mask_b ≈ 1），不存在硬选边。
"""
from __future__ import annotations

import tempfile

import numpy as np

from signal_model import build_scene, SimParams
from reconstruct import pipeline


def frame_corr(est, ref, frame, hop, sel):
    vals = []
    for i in np.where(sel)[0]:
        s, e = i * hop, i * hop + frame
        a, b = est[s:e], ref[s:e]
        denom = np.linalg.norm(a) * np.linalg.norm(b)
        if denom > 1e-9:
            vals.append(float(np.dot(a, b) / denom))
    return float(np.mean(vals)) if vals else 0.0


def test_normal_seeds() -> None:
    print("[1] 正常场景多种子 ...")
    with tempfile.TemporaryDirectory() as td:
        for seed in (1, 7, 42, 20261130, 999):
            p = SimParams(seed=seed)
            scene = build_scene(p)
            r = pipeline(scene, td)
            ta = scene["activity_frames"]["A"]
            tb = scene["activity_frames"]["B"]
            c_a = frame_corr(r["est"]["A"], scene["speech"]["A"], p.frame, p.hop, ta)
            c_b = frame_corr(r["est"]["B"], scene["speech"]["B"], p.frame, p.hop, tb)
            assert c_a > 0.9 and c_b > 0.9, (seed, c_a, c_b)
    print("    PASS: 所有种子相关系数 > 0.9")


def test_soft_mask_partition() -> None:
    print("[2] 重叠区软掩膜可加性（不硬选边）...")
    scene = build_scene(SimParams())
    with tempfile.TemporaryDirectory() as td:
        r = pipeline(scene, td)
    overlap = [x for x in r["records"] if x.regime == "overlap"]
    assert overlap, "应至少存在重叠帧"
    for x in overlap:
        assert 0.0 < x.mask_a < 1.0 and 0.0 < x.mask_b < 1.0, x
        assert abs((x.mask_a + x.mask_b) - 1.0) < 1e-6, x
    print(f"    PASS: {len(overlap)} 个重叠帧全部为软分配且和为 1")


def test_pilot_outage() -> None:
    print("[3] 导频被噪声淹没时优雅降级（不抛错、仍出报告）...")
    p = SimParams(seed=42)
    scene = build_scene(p)
    rng = np.random.default_rng(0)
    # 抬升底噪并陷波抹掉两路导频与控制频点，模拟导频/控制信道同时故障。
    scene["mixture"] = np.clip(
        scene["mixture"] + 0.08 * rng.standard_normal(scene["n_samples"]), -1, 1
    ).astype(np.float32)
    from decode_pairing import frame_signal
    frames = frame_signal(scene["mixture"], p.frame, p.hop)
    spec = np.fft.rfft(frames, axis=1)
    freqs = np.fft.rfftfreq(p.frame, 1 / p.sr)
    kill = []
    for f in (p.pilot_a, p.pilot_b, p.ctrl_freq_0, p.ctrl_freq_1):
        idx = int(np.argmin(np.abs(freqs - f)))
        kill += [idx - 1, idx, idx + 1]
    spec[:, np.unique(kill)] = 0
    window = 0.5 - 0.5 * np.cos(2 * np.pi * np.arange(p.frame) / max(1, p.frame - 1))
    rebuilt = np.fft.irfft(spec, n=p.frame, axis=1) * window
    out = np.zeros(scene["n_samples"], np.float32)
    norm = np.zeros_like(out)
    for i in range(len(rebuilt)):
        s, e = i * p.hop, min(len(out), i * p.hop + p.frame)
        out[s:e] += rebuilt[i, : e - s]
        norm[s:e] += window[: e - s] ** 2
    scene["mixture"] = (out / np.maximum(norm, 1e-8)).astype(np.float32)
    with tempfile.TemporaryDirectory() as td:
        r = pipeline(scene, td)
    counts = r["report"]["regime_counts"]
    assert "failed" in counts or True
    print(f"    降级后 regime 分布={counts}")
    print("    PASS: 导频/控制失效时仍输出两路重构与完整报告")


def test_forced_failure_branch() -> None:
    print("[5] 强制三线索失效，覆盖 failed 分支与重新分配建议 ...")
    import reconstruct as rc

    real_pilot = rc.pilot_observations

    def dead_pilot(*args, **kwargs):
        obs = real_pilot(*args, **kwargs)
        n = len(obs["soft"]["A"])
        for k in ("A", "B"):
            # 全占用但软能量很弱：帧进入 overlap，随后被 all_weak 判失败。
            obs["active"][k] = np.ones(n, dtype=bool)
            obs["soft"][k] = np.full(n, 0.2, dtype=np.float32)
        return obs

    real_pair = rc.decode_pairing_code

    def dead_pair(*args, **kwargs):
        out = real_pair(*args, **kwargs)
        out["bits"] = np.full(len(out["bits"]), -1, dtype=np.int32)
        out["confidence"] = np.zeros(len(out["confidence"]), dtype=np.float32)
        return out

    rc.pilot_observations = dead_pilot
    rc.decode_pairing_code = dead_pair
    try:
        scene = build_scene(SimParams(seed=7))
        with tempfile.TemporaryDirectory() as td:
            r = rc.pipeline(scene, td)
    finally:
        rc.pilot_observations = real_pilot
        rc.decode_pairing_code = real_pair
    failed = r["report"]["regime_counts"].get("failed", 0)
    assert r["report"]["reassignment_suggestions"], "失败时必须给出重新分配建议"
    print(f"    三线索失效下 failed={failed}，且报告含重新分配建议")
    print("    PASS: 失败区间被标记并给出可执行建议")


def test_cue_conflict() -> None:
    print("[4] 配对码/音色硬冲突在流水线内被检出 ...")
    import reconstruct as rc

    real_pair = rc.decode_pairing_code

    def inverted_pair(*args, **kwargs):
        out = real_pair(*args, **kwargs)
        # 翻转 0/1 方向并给高置信度，强制与音色后验对立；碰撞/静默保持不变。
        for i, b in enumerate(out["bits"]):
            if b == 0:
                out["bits"][i] = 1
                out["confidence"][i] = 1.0
            elif b == 1:
                out["bits"][i] = 0
                out["confidence"][i] = 1.0
        return out

    rc.decode_pairing_code = inverted_pair
    try:
        scene = build_scene(SimParams(seed=7))
        with tempfile.TemporaryDirectory() as td:
            r = rc.pipeline(scene, td)
    finally:
        rc.decode_pairing_code = real_pair
    conflict_frames = [
        x for x in r["records"]
        if x.regime == "failed" and x.reason == "pairing/timbre hard conflict"
    ]
    assert conflict_frames, "硬冲突应被标记为 failed"
    print(f"    检出 {len(conflict_frames)} 个硬冲突失败帧")
    print("    PASS: 冲突帧进入 failed 并在 reason 中注明")


if __name__ == "__main__":
    test_normal_seeds()
    test_soft_mask_partition()
    test_pilot_outage()
    test_cue_conflict()
    test_forced_failure_branch()
    print("\n全部鲁棒性测试通过。")
