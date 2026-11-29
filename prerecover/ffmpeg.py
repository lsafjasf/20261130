from __future__ import annotations

import os
import subprocess
from dataclasses import dataclass
from pathlib import Path

from .models import RecoveryError


def _binary() -> str:
    return os.environ.get("FFMPEG_BIN", "ffmpeg")


def _clip(text: str, limit: int = 4000) -> str:
    text = text.strip()
    if len(text) <= limit:
        return text
    return text[:limit] + "\n...[diagnostics truncated]"


@dataclass(frozen=True)
class DecodeResult:
    ok: bool
    command: tuple[str, ...]
    diagnostics: str

    def as_dict(self) -> dict[str, object]:
        return {
            "ok": self.ok,
            "command": list(self.command),
            "diagnostics": self.diagnostics,
        }


def extract_segment(
    source: Path,
    destination: Path,
    start: float,
    duration: float,
    *,
    has_audio: bool,
    timeout: float = 600.0,
) -> None:
    command = [
        _binary(),
        "-hide_banner",
        "-nostdin",
        "-loglevel",
        "error",
        "-ss",
        f"{start:.6f}",
        "-i",
        str(source),
        "-t",
        f"{duration:.6f}",
        "-map",
        "0:v:0",
    ]
    if has_audio:
        command.extend(["-map", "0:a:0"])
    command.extend(
        [
            "-c",
            "copy",
            "-avoid_negative_ts",
            "make_zero",
            "-y",
            str(destination),
        ]
    )
    try:
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise RecoveryError("ffmpeg not found; install FFmpeg first") from exc
    except subprocess.TimeoutExpired as exc:
        raise RecoveryError("ffmpeg timed out while isolating the keyframe range") from exc
    if result.returncode != 0 or not destination.is_file():
        raise RecoveryError(
            "ffmpeg could not isolate the keyframe range: "
            + (_clip(result.stderr) or "no diagnostics")
        )


def validate_stream(
    source: Path,
    selector: str,
    start: float,
    duration: float,
    *,
    timeout: float = 600.0,
) -> DecodeResult:
    if selector.startswith("0:v"):
        sink = ["-f", "rawvideo", "-pix_fmt", "yuv420p"]
    else:
        sink = ["-f", "f32le"]
    command = [
        _binary(),
        "-hide_banner",
        "-nostdin",
        "-loglevel",
        "error",
        "-xerror",
        "-err_detect",
        "explode",
        "-ss",
        f"{start:.6f}",
        "-i",
        str(source),
        "-t",
        f"{duration:.6f}",
        "-map",
        selector,
        *sink,
        "-y",
        os.devnull,
    ]
    try:
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise RecoveryError("ffmpeg not found; install FFmpeg first") from exc
    except subprocess.TimeoutExpired as exc:
        return DecodeResult(
            ok=False,
            command=tuple(command),
            diagnostics="strict decode timed out",
        )
    diagnostics = _clip(result.stderr)
    return DecodeResult(
        ok=result.returncode == 0 and not diagnostics,
        command=tuple(command),
        diagnostics=diagnostics,
    )


def export_clip(
    source: Path,
    destination: Path,
    start: float,
    duration: float,
    *,
    has_audio: bool,
    timeout: float = 1800.0,
) -> tuple[str, ...]:
    command = [
        _binary(),
        "-hide_banner",
        "-nostdin",
        "-loglevel",
        "error",
        "-xerror",
        "-err_detect",
        "explode",
        "-ss",
        f"{start:.6f}",
        "-i",
        str(source),
        "-t",
        f"{duration:.6f}",
        "-map",
        "0:v:0",
    ]
    if has_audio:
        command.extend(["-map", "0:a:0"])
    command.extend(
        [
            "-c:v",
            "libx264",
            "-preset",
            "medium",
            "-crf",
            "18",
            "-pix_fmt",
            "yuv420p",
        ]
    )
    if has_audio:
        command.extend(["-c:a", "aac", "-b:a", "192k"])
    command.extend(
        [
            "-sn",
            "-movflags",
            "+faststart",
            "-avoid_negative_ts",
            "make_zero",
            "-y",
            str(destination),
        ]
    )
    try:
        result = subprocess.run(
            command,
            capture_output=True,
            text=True,
            timeout=timeout,
            check=False,
        )
    except FileNotFoundError as exc:
        raise RecoveryError("ffmpeg not found; install FFmpeg first") from exc
    except subprocess.TimeoutExpired as exc:
        raise RecoveryError("ffmpeg timed out while exporting the clip") from exc
    diagnostics = _clip(result.stderr)
    if result.returncode != 0 or diagnostics:
        raise RecoveryError(
            "ffmpeg could not export a clean clip: "
            + (diagnostics or "no diagnostics")
        )
    return tuple(command)
