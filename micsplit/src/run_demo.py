"""端到端演示：合成同 ID 混叠场景 -> 三线索重构 -> 与真值对照 -> 出报告。"""
from __future__ import annotations

import json
import os

import numpy as np

from signal_model import build_scene, SimParams
from reconstruct import pipeline


def frame_corr(est: np.ndarray, ref: np.ndarray, frame: int, hop: int) -> float:
    """帧级波形相关系数，衡量重构样本区间与真值的吻合度。"""
    n_frames = 1 + (len(ref) - frame) // hop
    vals = []
    for i in range(n_frames):
        s, e = i * hop, i * hop + frame
        a, b = est[s:e], ref[s:e]
        denom = np.linalg.norm(a) * np.linalg.norm(b)
        if denom > 1e-9:
            vals.append(float(np.dot(a, b) / denom))
    return float(np.mean(vals)) if vals else 0.0


def assignment_accuracy(records, truth_a, truth_b):
    """以真值占用核对单讲帧归属是否正确。"""
    correct = total = 0
    for r in records:
        i = r.frame
        if r.regime == "solo_A":
            total += 1
            correct += int(truth_a[i] and not truth_b[i])
        elif r.regime == "solo_B":
            total += 1
            correct += int(truth_b[i] and not truth_a[i])
    return (correct / total if total else 1.0), total


def main() -> None:
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    data_dir, out_dir = os.path.join(root, "data"), os.path.join(root, "output")
    os.makedirs(data_dir, exist_ok=True)
    os.makedirs(out_dir, exist_ok=True)

    params = SimParams()
    scene = build_scene(params)
    np.savez(
        os.path.join(data_dir, "scene.npz"),
        mixture=scene["mixture"],
        speech_A=scene["speech"]["A"], speech_B=scene["speech"]["B"],
        pilot_A=scene["pilots"]["A"], pilot_B=scene["pilots"]["B"],
        activity_A=scene["activity_frames"]["A"],
        activity_B=scene["activity_frames"]["B"],
        pairing_code=scene["pairing_code_frames"],
    )

    result = pipeline(scene, out_dir=out_dir)

    frame, hop = params.frame, params.hop
    metrics = {
        "corr_A": round(frame_corr(result["est"]["A"], scene["speech"]["A"], frame, hop), 4),
        "corr_B": round(frame_corr(result["est"]["B"], scene["speech"]["B"], frame, hop), 4),
    }
    acc, n_solo = assignment_accuracy(
        result["records"],
        scene["activity_frames"]["A"], scene["activity_frames"]["B"],
    )
    metrics["solo_assignment_accuracy"] = round(acc, 4)
    metrics["solo_frames_evaluated"] = n_solo
    metrics["regime_counts"] = result["report"]["regime_counts"]
    with open(os.path.join(out_dir, "metrics.json"), "w", encoding="utf-8") as f:
        json.dump(metrics, f, ensure_ascii=False, indent=2)

    print("=== 同 ID 双话筒重构演示 ===")
    print(json.dumps(metrics, ensure_ascii=False, indent=2))
    print("\n报告:", os.path.join(out_dir, "report.json"))
    print("帧表:", os.path.join(out_dir, "frame_assignment.jsonl"))


if __name__ == "__main__":
    main()
