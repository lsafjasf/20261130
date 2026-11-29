from __future__ import annotations

import json
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from prerecover.ffmpeg import validate_stream
from prerecover.models import (
    AudioInfo,
    AudioSampleInfo,
    MediaInfo,
    PacketInfo,
    RecoveryError,
    VideoInfo,
)
from prerecover.recovery import (
    StartCandidate,
    choose_candidate,
    detect_pts_gaps,
    iter_candidates,
    trigger_offset,
)
from prerecover.service import recover


def media_with(
    *,
    keyframes: list[float],
    audio_start: float | None = 0.0,
    duration: float = 6.0,
) -> MediaInfo:
    packets = [
        PacketInfo(pts=value, dts=value, duration=0.04, keyframe=True)
        for value in keyframes
    ]
    video = VideoInfo(
        index=0,
        codec="h264",
        width=320,
        height=180,
        frame_rate=25.0,
        first_packet=PacketInfo(
            pts=0.0,
            dts=0.0,
            duration=0.04,
            keyframe=bool(keyframes and keyframes[0] == 0.0),
        ),
        keyframes=packets,
        packets=packets,
    )
    audio = None
    if audio_start is not None:
        audio = AudioInfo(
            index=1,
            codec="pcm_s16le",
            sample_rate=48000,
            channels=2,
            first_sample=AudioSampleInfo(
                pts=audio_start,
                duration=1024 / 48000,
                nb_samples=1024,
                sample_rate=48000,
            ),
            packets=[
                PacketInfo(
                    pts=audio_start,
                    dts=audio_start,
                    duration=1024 / 48000,
                    keyframe=True,
                )
            ],
            duration=duration,
        )
    return MediaInfo(
        path=Path("/tmp/source.mov"),
        start_time=0.0,
        duration=duration,
        video=video,
        audio=audio,
    )


class SelectionTests(unittest.TestCase):
    def test_mid_gop_buffer_starts_at_first_retained_keyframe(self) -> None:
        candidates = iter_candidates(
            media_with(keyframes=[2.0, 4.0]),
            desired_start=0.0,
            trigger=6.0,
        )
        self.assertEqual(
            [(item.keyframe_anchor, item.start) for item in candidates],
            [(2.0, 2.0), (4.0, 4.0)],
        )

    def test_retained_keyframe_allows_exact_requested_start(self) -> None:
        candidates = iter_candidates(
            media_with(keyframes=[0.0, 2.0]),
            desired_start=1.0,
            trigger=6.0,
        )
        self.assertEqual(candidates[0], StartCandidate(0.0, 1.0))

    def test_later_pcm_sample_constrains_start(self) -> None:
        candidates = iter_candidates(
            media_with(keyframes=[0.0, 2.0], audio_start=2.5),
            desired_start=2.5,
            trigger=6.0,
        )
        self.assertEqual(candidates[0], StartCandidate(2.0, 2.5))

    def test_choose_skips_keyframe_that_fails_strict_decode(self) -> None:
        candidates = [
            StartCandidate(0.0, 0.0),
            StartCandidate(2.0, 2.0),
        ]

        def check(candidate: StartCandidate):
            from prerecover.recovery import CandidateCheck

            return CandidateCheck(
                candidate=candidate,
                ok=candidate.keyframe_anchor == 2.0,
                message="bad reference chain" if candidate.keyframe_anchor == 0 else "",
            )

        chosen, checks = choose_candidate(candidates, check)
        self.assertEqual(chosen, StartCandidate(2.0, 2.0))
        self.assertEqual([item.ok for item in checks], [False, True])

    def test_all_bad_keyframes_are_blocked(self) -> None:
        candidates = [StartCandidate(0.0, 0.0)]

        def check(candidate: StartCandidate):
            from prerecover.recovery import CandidateCheck

            return CandidateCheck(candidate=candidate, ok=False, message="broken")

        with self.assertRaises(RecoveryError):
            choose_candidate(candidates, check)

    def test_trigger_defaults_to_end(self) -> None:
        self.assertEqual(trigger_offset(media_with(keyframes=[0.0]), "end"), 6.0)

    def test_pts_gap_is_reported(self) -> None:
        packets = [
            PacketInfo(pts=0.0, dts=0.0, duration=0.04, keyframe=True),
            PacketInfo(pts=0.04, dts=0.04, duration=0.04, keyframe=False),
            PacketInfo(pts=0.80, dts=0.80, duration=0.04, keyframe=False),
        ]
        gaps = detect_pts_gaps(packets, origin=0.0, start=0.0, end=1.0)
        self.assertEqual(len(gaps), 1)
        self.assertAlmostEqual(gaps[0]["gap_seconds"], 0.76, places=3)


@unittest.skipUnless(shutil.which("ffmpeg") and shutil.which("ffprobe"), "FFmpeg required")
class ExportIntegrationTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.temp = tempfile.TemporaryDirectory()
        cls.root = Path(cls.temp.name)
        cls.source = cls.root / "source.mov"
        command = [
            "ffmpeg",
            "-hide_banner",
            "-loglevel",
            "error",
            "-f",
            "lavfi",
            "-i",
            "testsrc2=size=160x90:rate=25",
            "-f",
            "lavfi",
            "-i",
            "sine=frequency=440:sample_rate=48000",
            "-t",
            "4",
            "-c:v",
            "libx264",
            "-bf",
            "0",
            "-g",
            "50",
            "-keyint_min",
            "50",
            "-sc_threshold",
            "0",
            "-pix_fmt",
            "yuv420p",
            "-c:a",
            "pcm_s16le",
            str(cls.source),
        ]
        subprocess.run(command, check=True, capture_output=True, text=True)

    @classmethod
    def tearDownClass(cls) -> None:
        cls.temp.cleanup()

    def test_exports_clean_clip_and_reports(self) -> None:
        output = self.root / "clean-output"
        report = recover(
            self.source,
            output,
            pre_roll=2.0,
            output_name="pre-event.mp4",
        )
        self.assertEqual(report["status"], "exported")
        self.assertEqual(
            report["selected_range"]["complete_start_offset_seconds"], 2.0
        )
        clip = output / "pre-event.mp4"
        self.assertTrue(clip.is_file())
        self.assertTrue((output / "recovery-report.json").is_file())
        markdown = (output / "recovery-report.md").read_text(encoding="utf-8")
        self.assertIn("首个 PCM 样本", markdown)
        self.assertIn("成片二次解码校验", markdown)
        decoded = validate_stream(clip, "0:v:0", 0.0, 2.0)
        self.assertTrue(decoded.ok, decoded.diagnostics)
        saved = json.loads((output / "recovery-report.json").read_text(encoding="utf-8"))
        self.assertEqual(saved["status"], "exported")

    def test_dry_run_writes_no_media(self) -> None:
        output = self.root / "dry-output"
        report = recover(self.source, output, pre_roll=2.0, dry_run=True)
        self.assertEqual(report["status"], "ready")
        self.assertFalse((output / "pre-event.mp4").exists())
        self.assertTrue((output / "recovery-report.md").is_file())

    def test_decode_failure_never_produces_black_clip(self) -> None:
        probe = subprocess.run(
            [
                "ffprobe",
                "-v",
                "error",
                "-select_streams",
                "v:0",
                "-show_entries",
                "packet=pts_time,pos,size",
                "-of",
                "json",
                str(self.source),
            ],
            check=True,
            capture_output=True,
            text=True,
        )
        packets = json.loads(probe.stdout)["packets"]
        target = next(
            item
            for item in packets
            if abs(float(item["pts_time"]) - 3.2) < 0.001
        )
        data = bytearray(self.source.read_bytes())
        pos = int(target["pos"])
        size = int(target["size"])
        data[pos : pos + size] = b"\xff" * size
        corrupt = self.root / "corrupt.mov"
        corrupt.write_bytes(data)

        output = self.root / "corrupt-output"
        report = recover(corrupt, output)
        self.assertEqual(report["status"], "blocked")
        self.assertFalse((output / "pre-event.mp4").exists())
        self.assertFalse((output / ".pre-event.partial.mp4").exists())
        markdown = (output / "recovery-report.md").read_text(encoding="utf-8")
        self.assertIn("已阻止导出", markdown)
        self.assertIn("不补黑场", markdown)


if __name__ == "__main__":
    unittest.main()
