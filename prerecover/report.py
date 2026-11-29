from __future__ import annotations

import json
from pathlib import Path
from typing import Any


def _seconds(value: Any) -> str:
    if value is None:
        return "n/a"
    try:
        return f"{float(value):.3f}s"
    except (TypeError, ValueError):
        return str(value)


def _status_label(status: str) -> str:
    return {
        "exported": "已导出",
        "ready": "校验通过（仅分析）",
        "blocked": "已阻止导出",
    }.get(status, status)


def _packet_line(packet: dict[str, Any] | None) -> str:
    if not packet:
        return "无"
    keyframe = "关键帧" if packet.get("keyframe") else "非关键帧"
    return (
        f"PTS {_seconds(packet.get('pts_seconds'))}，"
        f"偏移 {_seconds(packet.get('offset_seconds'))}，{keyframe}"
    )


def render_markdown(report: dict[str, Any]) -> str:
    source = report.get("source") or {}
    trigger = report.get("trigger") or {}
    request = report.get("request") or {}
    selected = report.get("selected_range") or {}
    gap = report.get("buffer_gap") or {}
    video = source.get("video") or {}
    audio = source.get("audio") or {}
    validation = report.get("decode_validation") or {}
    output_validation = report.get("output_validation") or {}
    output = report.get("output") or {}
    error = report.get("error") or {}

    lines = [
        "# 相机预录恢复报告",
        "",
        f"- 状态：**{_status_label(str(report.get('status')))}**",
        "- 缺失媒体策略：阻止导出；不补黑场、不补静音。",
        f"- 源文件：`{source.get('path', 'n/a')}`",
        f"- 源时间轴：起始 {_seconds(source.get('start_time_seconds'))}，"
        f"时长 {_seconds(source.get('duration_seconds'))}",
        f"- 触发点：{_seconds(trigger.get('offset_seconds'))}"
        f"（源 PTS {_seconds(trigger.get('source_pts_seconds'))}）",
        f"- 请求预录：{_seconds(request.get('pre_roll_seconds'))}，"
        f"名义起点 {_seconds(request.get('nominal_start_offset_seconds'))}",
        "",
        "## 可完整恢复范围",
        "",
        f"- 恢复起点：{_seconds(selected.get('complete_start_offset_seconds'))}"
        f"（源 PTS {_seconds(selected.get('complete_start_source_pts_seconds'))}）",
        f"- 恢复终点：{_seconds(selected.get('complete_end_offset_seconds'))}",
        f"- 可导出时长：{_seconds(selected.get('duration_seconds'))}",
        f"- 使用的关键帧锚点：{_seconds(selected.get('keyframe_anchor_offset_seconds'))}",
        f"- 丢弃的前导前缀：{_seconds(selected.get('leading_prefix_discarded_seconds'))}",
        "",
        "## 缓冲缺口",
        "",
        f"- 缺口时长：{_seconds(gap.get('gap_seconds'))}",
        f"- 缺口范围：{_seconds(gap.get('gap_start_offset_seconds'))} 至 "
        f"{_seconds(gap.get('gap_end_offset_seconds'))}",
        f"- 说明：{gap.get('reason', '无')}",
    ]
    skipped = gap.get("skipped_keyframes_seconds") or []
    if skipped:
        lines.append(
            "- 因严格解码失败而跳过的关键帧："
            + "、".join(_seconds(item) for item in skipped)
        )

    lines.extend(
        [
            "",
            "## 视频起点依据",
            "",
            f"- 编码：{video.get('codec', 'n/a')}，"
            f"{video.get('width', '?')}x{video.get('height', '?')}，"
            f"{video.get('frame_rate', 'n/a')} fps",
            f"- 首个呈现包：{_packet_line(video.get('first_presentation_packet'))}",
            f"- 首个关键帧：{_packet_line(video.get('first_keyframe'))}",
        ]
    )

    lines.extend(["", "## 音频起点依据", ""])
    if audio:
        kind = "PCM" if audio.get("is_pcm") else "音频"
        sample = audio.get("first_audio_sample") or {}
        lines.extend(
            [
                f"- 编码：{audio.get('codec', 'n/a')}，"
                f"{audio.get('sample_rate', '?')} Hz，"
                f"{audio.get('channels', '?')} 声道",
                f"- 首个 {kind} 样本：PTS {_seconds(sample.get('first_sample_pts_seconds'))}，"
                f"偏移 {_seconds(sample.get('offset_seconds'))}，"
                f"{sample.get('nb_samples', 'n/a')} 样本/帧",
            ]
        )
    else:
        lines.append("- 源文件没有音频流。")

    continuity = report.get("continuity") or {}
    video_gaps = continuity.get("video_pts_gaps") or []
    audio_gaps = continuity.get("audio_pts_gaps") or []
    lines.extend(
        [
            "",
            "## 时间戳连续性",
            "",
            f"- 视频 PTS 缺口：{len(video_gaps)} 个",
            f"- 音频 PTS 缺口：{len(audio_gaps)} 个",
        ]
    )
    for item in [*video_gaps, *audio_gaps]:
        lines.append(
            f"- {_seconds(item.get('after_seconds'))} -> "
            f"{_seconds(item.get('before_seconds'))}，"
            f"缺口 {_seconds(item.get('gap_seconds'))}"
        )

    lines.extend(["", "## 严格解码校验", ""])
    if validation:
        lines.append(
            "- 模式：`-xerror -err_detect explode`；不使用补帧、黑场或静音填充。"
        )
        for name, label in (("video", "视频"), ("audio", "音频")):
            result = validation.get(name)
            if not result:
                lines.append(f"- {label}：未校验")
                continue
            state = "通过" if result.get("ok") else "失败"
            lines.append(f"- {label}：{state}")
            diagnostics = result.get("diagnostics")
            if diagnostics:
                lines.append(f"  - 诊断：`{diagnostics}`")
    else:
        lines.append("- 未执行：尚未确定恢复边界。")

    if output_validation:
        lines.extend(["", "## 成片二次解码校验", ""])
        for name, label in (("video", "视频"), ("audio", "音频")):
            result = output_validation.get(name)
            if not result:
                lines.append(f"- {label}：无此流")
                continue
            state = "通过" if result.get("ok") else "失败"
            lines.append(f"- {label}：{state}")
            diagnostics = result.get("diagnostics")
            if diagnostics:
                lines.append(f"  - 诊断：`{diagnostics}`")

    lines.extend(["", "## 输出", ""])
    if output:
        lines.extend(
            [
                f"- 文件：`{output.get('path')}`",
                f"- 时长：{_seconds(output.get('duration_seconds'))}",
                f"- 大小：{output.get('size_bytes', 'n/a')} bytes",
                f"- SHA-256：`{output.get('sha256', 'n/a')}`",
                f"- 首视频包为关键帧：{output.get('first_video_packet_keyframe')}",
            ]
        )
    elif report.get("status") == "blocked":
        lines.append("- 未写入成片。解码失败或边界不完整，拒绝以黑场伪装。")
    else:
        lines.append("- 仅分析模式，未写媒体文件。")

    if error:
        lines.extend(["", "## 阻止原因", "", f"- {error.get('message', '未知错误')}"])
        details = error.get("details")
        if details:
            lines.append(f"- 详情：`{json.dumps(details, ensure_ascii=False)}`")

    return "\n".join(lines).rstrip() + "\n"


def write_reports(output_dir: Path, report: dict[str, Any]) -> tuple[Path, Path]:
    json_path = output_dir / "recovery-report.json"
    markdown_path = output_dir / "recovery-report.md"
    json_path.write_text(
        json.dumps(report, ensure_ascii=False, indent=2) + "\n",
        encoding="utf-8",
    )
    markdown_path.write_text(render_markdown(report), encoding="utf-8")
    return json_path, markdown_path
