"""End-to-end demo of the transactional director macro.

Run:  python3 demo.py

Scenario B reproduces the reported incident: network jitter lets the camera
cut land but the audio-follow command keeps failing. Without a transaction
this leaves CAM2 picture with CAM1 sound on air; here the engine rolls the
cut back to the last complete scene and prints every step's result.
"""

from director import MacroEngine, MockSwitcher, SceneState
from director.reporter import render_text


def main() -> None:
    macro_name, steps = MacroEngine.load_macro("macros/cut_camera2.json")

    # A. Healthy run: full transaction commits.
    print("=" * 78)
    print("场景 A: 网络正常")
    print("=" * 78)
    switcher_a = MockSwitcher(SceneState("CAM1", "CAM1"))
    print(render_text(MacroEngine(switcher_a).run(macro_name, steps)))

    # B. Original incident: cut lands, audio follow dies in sustained jitter.
    print("\n" + "=" * 78)
    print("场景 B: 网络抖动，切机位成功但音频跟随持续失败（事故重现）")
    print("=" * 78)
    switcher_b = MockSwitcher(SceneState("CAM1", "CAM1"))
    switcher_b.inject_faults("audio_follow", ["jitter", "jitter", "jitter"])
    print(render_text(MacroEngine(switcher_b).run(macro_name, steps)))

    # C. Transient single jitter: bounded retry recovers, no rollback needed.
    print("\n" + "=" * 78)
    print("场景 C: 单次抖动，重试后恢复")
    print("=" * 78)
    switcher_c = MockSwitcher(SceneState("CAM1", "CAM1"))
    switcher_c.inject_faults("cut_to", ["jitter", None])
    print(render_text(MacroEngine(switcher_c).run(macro_name, steps)))

    # D. Precheck: broken baseline is refused before any mutation.
    print("\n" + "=" * 78)
    print("场景 D: 起始场景已不一致，前置检查拒绝执行")
    print("=" * 78)
    switcher_d = MockSwitcher(SceneState("CAM2", "CAM1"))
    print(render_text(MacroEngine(switcher_d).run(macro_name, steps)))

    print("\n最终设备读回:")
    for label, switcher in (
        ("A", switcher_a), ("B", switcher_b),
        ("C", switcher_c), ("D", switcher_d),
    ):
        scene = switcher.snapshot()
        print(f"  场景 {label}: {scene.to_dict()} complete={scene.is_complete}")


if __name__ == "__main__":
    main()
