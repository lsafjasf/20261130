package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// 公共参考参数: 两路输入统一套到同一参考后再比较。
const (
	refFrameW     = 64    // 分析帧宽
	refFrameH     = 36    // 分析帧高
	refSampleRate = 16000 // 音频重采样率
	refLUFS       = -23.0 // 增益归一目标
)

// normalizeVideo 抽帧: 统一帧率、分辨率、灰度(去色彩差异), 输出 rawvideo gray。
func normalizeVideo(input, workDir, tag string, fps float64) (string, error) {
	out := filepath.Join(workDir, tag+".gray")
	vf := fmt.Sprintf("fps=%g,scale=%d:%d,format=gray", fps, refFrameW, refFrameH)
	cmd := exec.Command("ffmpeg", "-y", "-v", "error",
		"-i", input, "-an", "-vf", vf, "-f", "rawvideo", "-pix_fmt", "gray", out)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("抽帧 %s: %w\n%s", tag, err, combined)
	}
	return out, nil
}

// normalizeAudio 统一采样率/声道, 并按测得响度补偿到 refLUFS, 输出 s16le PCM。
func normalizeAudio(input, workDir, tag string, gainDB float64) (string, error) {
	out := filepath.Join(workDir, tag+".pcm")
	af := fmt.Sprintf("volume=%gdB,aresample=%d", gainDB, refSampleRate)
	cmd := exec.Command("ffmpeg", "-y", "-v", "error",
		"-i", input, "-vn", "-ac", "1", "-af", af,
		"-f", "s16le", "-acodec", "pcm_s16le", out)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("音频归一 %s: %w\n%s", tag, err, combined)
	}
	return out, nil
}

// extractSubtitles 抽取内嵌字幕为 SRT; 无字幕流时返回空。
func extractSubtitles(input, workDir, tag string) (string, error) {
	out := filepath.Join(workDir, tag+".srt")
	cmd := exec.Command("ffmpeg", "-y", "-v", "error",
		"-i", input, "-map", "0:s:0", "-c:s", "srt", out)
	if combined, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("字幕抽取 %s: %w\n%s", tag, err, combined)
	}
	if st, err := os.Stat(out); err != nil || st.Size() == 0 {
		return "", nil
	}
	return out, nil
}
