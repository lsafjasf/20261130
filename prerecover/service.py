from __future__ import annotations

import hashlib
import os
from datetime import datetime, timezone
from pathlib import Path
from typing import Any

from .ffmpeg import DecodeResult, export_clip, extract_segment, validate_stream
from .models import MediaInfo, PacketInfo, RecoveryError, RecoverySelection
from .probe import probe_media
from .recovery import (
    CandidateCheck,
    StartCandidate,
    choose_candidate,
    detect_pts_gaps,
    first_audio_sample,
    iter_candidates,
    requested_start,
    selection_from_candidate,
    trigger_offset,
)
from .report import write_reports


def _packet_view(packet: PacketInfo | None, origin: float) -> dict[str, Any] | None:
    if packet is None:
        return None
    result = packet.as_dict()
    if packet.pts is not None:
        result["offset_seconds"] = packet.pts - origin
    return result


def _packet_end(packets: list[PacketInfo], origin: float) -> float | None:
    ends = [
        packet.pts + packet.duration - origin
        for packet in packets
        if packet.pts is not None and packet.duration is not None
    ]
    return max(ends) if ends else None


def _source_view(media: MediaInfo) -> dict[str, Any]:
    video = media.video
    audio = media.audio
    result: dict[str, Any] = {
        "path": str(media.path),
        "start_time_seconds": media.start_time,
        "duration_seconds": media.duration,
        "video": None,
        "audio": None,
    }
    if video is not None:
        result["video"] = {
            "stream_index": video.index,
            "codec": video.codec,
            "width": video.width,
            "height": video.height,
            "frame_rate": video.frame_rate,
            "end_offset_seconds": _packet_end(video.packets, media.start_time),
            "first_presentation_packet": _packet_view(
                video.first_packet, media.start_time
            ),
            "first_keyframe": _packet_view(
                video.keyframes[0] if video.keyframes else None,
                media.start_time,
            ),
            "keyframes": [
                _packet_view(packet, media.start_time)
                for packet in video.keyframes[:64]
            ],
        }
    if audio is not None:
        is_pcm = audio.codec.startswith("pcm_")
        sample = audio.first_sample.as_dict() if audio.first_sample else None
        if sample is not None:
            sample["offset_seconds"] = audio.first_sample.pts - media.start_time  # type: ignore[union-attr]
        result["audio"] = {
            "stream_index": audio.index,
            "codec": audio.codec,
            "is_pcm": is_pcm,
            "sample_rate": audio.sample_rate,
            "channels": audio.channels,
            "duration_seconds": audio.duration,
            "end_offset_seconds": _packet_end(audio.packets, media.start_time),
            "first_audio_sample": sample,
        }
    return result


def _gap_explanation(selection: RecoverySelection) -> str:
    reasons: list[str] = []
    first_keyframe = selection.first_keyframe
    if selection.skipped_keyframes:
        skipped = "、".join(f"{item:.3f}s" for item in selection.skipped_keyframes)
        reasons.append(
            f"关键帧 {skipped} 的候选片段未通过严格解码或 PTS 连续性校验，已跳过；"
        )
    elif first_keyframe is not None and first_keyframe > 0.002:
        reasons.append(
            "循环缓冲从 GOP 中间开始；首个可独立解码关键帧前没有完整参考链，"
        )
    audio_start = selection.first_audio_sample
    if (
        audio_start is not None
        and audio_start > selection.requested_start + 0.05
    ):
        reasons.append(
            f"首个可解码 PCM/音频样本在 {audio_start:.3f}s，此前没有可用音频样本；"
        )
    if reasons:
        return "".join(reasons) + (
            f"可完整恢复起点为 {selection.recover_start:.3f}s。"
        )
    gap = max(0.0, selection.recover_start - selection.requested_start)
    if gap > 0.002:
        return (
            "请求的预录窗口早于缓冲区仍保留的完整媒体；"
            f"缺少前 {gap:.3f}s，无法在不伪造画面的前提下补齐。"
        )
    return "文件起点已有完整参考链，未发现额外缓冲缺口。"


def _checks_view(checks: list[CandidateCheck]) -> list[dict[str, Any]]:
    return [
        {
            "keyframe_anchor_seconds": item.candidate.keyframe_anchor,
            "start_seconds": item.candidate.start,
            "ok": item.ok,
            "diagnostics": item.message,
        }
        for item in checks
    ]


def _validation_view(
    video: DecodeResult | None,
    audio: DecodeResult | None,
) -> dict[str, Any]:
    return {
        "strict": True,
        "black_frame_substitution": False,
        "video": video.as_dict() if video else None,
        "audio": audio.as_dict() if audio else None,
    }


def _sha256(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1024 * 1024), b""):
            digest.update(chunk)
    return digest.hexdigest()


def _check_candidate(
    media: MediaInfo,
    candidate: StartCandidate,
    trigger: float,
    segment: Path,
) -> CandidateCheck:
    extract_span = trigger - candidate.keyframe_anchor
    validate_span = trigger - candidate.start
    if validate_span <= 0:
        return CandidateCheck(
            candidate=candidate,
            ok=False,
            message="keyframe is at or after the trigger",
        )
    try:
        extract_segment(
            media.path,
            segment,
            candidate.keyframe_anchor,
            extract_span,
            has_audio=media.audio is not None,
        )
    except RecoveryError as exc:
        return CandidateCheck(
            candidate=candidate,
            ok=False,
            message=str(exc),
        )
    offset = max(0.0, candidate.start - candidate.keyframe_anchor)
    result = validate_stream(
        segment,
        "0:v:0",
        offset,
        validate_span,
    )
    if not result.ok:
        return CandidateCheck(
            candidate=candidate,
            ok=False,
            message=result.diagnostics,
        )
    video_gaps = detect_pts_gaps(
        media.video.packets if media.video else [],
        media.start_time,
        candidate.start,
        trigger,
    )
    audio_gaps = (
        detect_pts_gaps(
            media.audio.packets,
            media.start_time,
            candidate.start,
            trigger,
        )
        if media.audio
        else []
    )
    if video_gaps or audio_gaps:
        parts = []
        if video_gaps:
            parts.append(
                "video PTS gaps: "
                + ", ".join(
                    f"{item['after_seconds']:.3f}->{item['before_seconds']:.3f}"
                    for item in video_gaps
                )
            )
        if audio_gaps:
            parts.append(
                "audio PTS gaps: "
                + ", ".join(
                    f"{item['after_seconds']:.3f}->{item['before_seconds']:.3f}"
                    for item in audio_gaps
                )
            )
        return CandidateCheck(
            candidate=candidate,
            ok=False,
            message="; ".join(parts),
        )
    return CandidateCheck(
        candidate=candidate,
        ok=True,
        message="",
    )


def _output_view(path: Path, media: MediaInfo, expected_duration: float) -> dict[str, Any]:
    duration_tolerance = max(0.25, 4.0 / (media.video.frame_rate or 25.0))
    if not path.is_file():
        raise RecoveryError("ffmpeg reported success but produced no output file")
    output = probe_media(path)
    if output.video is None or output.video.first_packet is None:
        raise RecoveryError("exported file has no decodable video stream")
    if not output.video.first_packet.keyframe:
        raise RecoveryError("exported file does not begin on a keyframe")
    if output.duration + duration_tolerance < expected_duration:
        raise RecoveryError(
            "exported duration is shorter than the recovered range "
            f"({output.duration:.3f}s < {expected_duration:.3f}s)"
        )
    return {
        "path": str(path),
        "size_bytes": path.stat().st_size,
        "sha256": _sha256(path),
        "duration_seconds": output.duration,
        "first_video_packet_keyframe": output.video.first_packet.keyframe,
    }


def recover(
    source: Path,
    output_dir: Path,
    *,
    trigger: str | float | None = "end",
    pre_roll: float | None = None,
    dry_run: bool = False,
    output_name: str = "pre-event.mp4",
    force: bool = False,
) -> dict[str, Any]:
    source = source.resolve()
    output_dir = output_dir.resolve()
    output_dir.mkdir(parents=True, exist_ok=True)
    destination = output_dir / output_name
    temp_name = Path(output_name)
    temporary = output_dir / f".{temp_name.stem}.partial{temp_name.suffix}"
    segment = output_dir / ".recovery-keyframe-segment.mkv"
    report: dict[str, Any] = {
        "schema_version": 1,
        "generated_at": datetime.now(timezone.utc).isoformat(),
        "status": "blocked",
        "policy": {
            "black_frame_substitution": False,
            "missing_media": "block_export",
        },
        "source": {"path": str(source)},
        "trigger": {"requested": trigger},
        "request": {"pre_roll_seconds": pre_roll},
        "selected_range": None,
        "buffer_gap": None,
        "continuity": None,
        "keyframe_candidates": [],
        "decode_validation": None,
        "output_validation": None,
        "output": None,
        "error": None,
    }

    try:
        if destination.resolve() == source:
            raise RecoveryError("output clip would overwrite the source file")
        media = probe_media(source)
        report["source"] = _source_view(media)
        if media.video is None:
            raise RecoveryError("source has no video stream")
        if media.audio is not None and media.audio.first_sample is None:
            raise RecoveryError(
                "source has an audio stream but no decodable audio sample"
            )

        event_at = trigger_offset(media, trigger)
        video_end = _packet_end(media.video.packets, media.start_time)
        video_tolerance = max(0.1, 2.0 / (media.video.frame_rate or 25.0))
        if video_end is not None and video_end + video_tolerance < event_at:
            raise RecoveryError(
                "video ends before the trigger and cannot cover the full range",
                details={
                    "video_end_offset_seconds": video_end,
                    "trigger_offset_seconds": event_at,
                },
            )
        if media.audio is not None:
            audio_end = _packet_end(media.audio.packets, media.start_time)
            audio_tolerance = max(
                0.25,
                2.0 * (
                    media.audio.first_sample.duration
                    if media.audio.first_sample
                    and media.audio.first_sample.duration
                    else 0.1
                ),
            )
            if audio_end is not None and audio_end + audio_tolerance < event_at:
                raise RecoveryError(
                    "audio ends before the trigger and cannot cover the full range",
                    details={
                        "audio_end_offset_seconds": audio_end,
                        "trigger_offset_seconds": event_at,
                    },
                )
        nominal_start = requested_start(event_at, pre_roll)
        audio_start = first_audio_sample(media)
        desired_start = max(nominal_start, audio_start or 0.0)
        report["trigger"] = {
            "requested": trigger,
            "offset_seconds": event_at,
            "source_pts_seconds": media.start_time + event_at,
        }
        report["request"] = {
            "pre_roll_seconds": pre_roll,
            "nominal_start_offset_seconds": nominal_start,
            "audio_constrained_start_offset_seconds": audio_start,
        }

        candidates = iter_candidates(media, desired_start, event_at)
        chosen, checks = choose_candidate(
            candidates,
            lambda candidate: _check_candidate(
                media, candidate, event_at, segment
            ),
        )
        report["keyframe_candidates"] = _checks_view(checks)
        skipped = [
            item.candidate.keyframe_anchor for item in checks if not item.ok
        ]
        selection = selection_from_candidate(
            media,
            chosen,
            event_at,
            nominal_start,
            skipped,
        )
        duration = event_at - selection.recover_start
        gap = max(0.0, selection.recover_start - nominal_start)
        report["selected_range"] = {
            "complete_start_offset_seconds": selection.recover_start,
            "complete_start_source_pts_seconds": (
                media.start_time + selection.recover_start
            ),
            "complete_end_offset_seconds": event_at,
            "duration_seconds": duration,
            "keyframe_anchor_offset_seconds": selection.keyframe_anchor,
            "leading_prefix_discarded_seconds": selection.recover_start,
        }
        report["buffer_gap"] = {
            "gap_seconds": gap,
            "gap_start_offset_seconds": nominal_start,
            "gap_end_offset_seconds": selection.recover_start,
            "reason": _gap_explanation(selection),
            "skipped_keyframes_seconds": list(selection.skipped_keyframes),
        }
        report["continuity"] = {
            "video_pts_gaps": detect_pts_gaps(
                media.video.packets,
                media.start_time,
                selection.recover_start,
                event_at,
            ),
            "audio_pts_gaps": (
                detect_pts_gaps(
                    media.audio.packets,
                    media.start_time,
                    selection.recover_start,
                    event_at,
                )
                if media.audio
                else []
            ),
        }

        video_check = validate_stream(
            segment,
            "0:v:0",
            selection.recover_start - selection.keyframe_anchor,
            duration,
        )
        audio_check = (
            validate_stream(
                segment,
                "0:a:0",
                selection.recover_start - selection.keyframe_anchor,
                duration,
            )
            if media.audio
            else None
        )
        report["decode_validation"] = _validation_view(video_check, audio_check)
        failures = []
        if not video_check.ok:
            failures.append("video: " + (video_check.diagnostics or "decode failed"))
        if audio_check is not None and not audio_check.ok:
            failures.append("audio: " + (audio_check.diagnostics or "decode failed"))
        if failures:
            raise RecoveryError(
                "strict decode validation failed; no clip was written",
                details={"failures": failures},
            )

        report["status"] = "ready"
        if dry_run:
            segment.unlink(missing_ok=True)
            write_reports(output_dir, report)
            return report
        if destination.exists() and not force:
            raise RecoveryError(
                f"output already exists: {destination}; use --force to replace it"
            )
        temporary.unlink(missing_ok=True)
        export_clip(
            segment,
            temporary,
            selection.recover_start - selection.keyframe_anchor,
            duration,
            has_audio=media.audio is not None,
        )
        output_video_check = validate_stream(
            temporary,
            "0:v:0",
            0.0,
            duration,
        )
        output_audio_check = (
            validate_stream(
                temporary,
                "0:a:0",
                0.0,
                duration,
            )
            if media.audio
            else None
        )
        report["output_validation"] = _validation_view(
            output_video_check,
            output_audio_check,
        )
        output_failures = []
        if not output_video_check.ok:
            output_failures.append(
                "video: " + (output_video_check.diagnostics or "decode failed")
            )
        if output_audio_check is not None and not output_audio_check.ok:
            output_failures.append(
                "audio: " + (output_audio_check.diagnostics or "decode failed")
            )
        if output_failures:
            raise RecoveryError(
                "exported clip failed independent strict decoding",
                details={"failures": output_failures},
            )
        report["output"] = _output_view(temporary, media, duration)
        os.replace(temporary, destination)
        report["output"]["path"] = str(destination)
        report["status"] = "exported"
        segment.unlink(missing_ok=True)
    except RecoveryError as exc:
        temporary.unlink(missing_ok=True)
        segment.unlink(missing_ok=True)
        report["status"] = "blocked"
        report["error"] = {
            "message": str(exc),
            "details": exc.details,
        }
    except Exception as exc:
        temporary.unlink(missing_ok=True)
        segment.unlink(missing_ok=True)
        report["status"] = "blocked"
        report["error"] = {
            "message": f"unexpected recovery failure: {exc}",
            "details": {"type": type(exc).__name__},
        }

    write_reports(output_dir, report)
    return report
