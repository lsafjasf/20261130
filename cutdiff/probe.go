package main

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type StreamInfo struct {
	CodecType      string `json:"codec_type"`
	CodecName      string `json:"codec_name"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	AvgFPS         string `json:"avg_frame_rate"`
	PixFmt         string `json:"pix_fmt"`
	ColorSpace     string `json:"color_space"`
	ColorTransfer  string `json:"color_transfer"`
	ColorPrimaries string `json:"color_primaries"`
	SampleRate     string `json:"sample_rate"`
	Channels       int    `json:"channels"`
}

type ProbeInfo struct {
	Streams []StreamInfo `json:"streams"`
	Format  struct {
		Duration string `json:"duration"`
	} `json:"format"`
}

func (p *ProbeInfo) Video() *StreamInfo {
	for i := range p.Streams {
		if p.Streams[i].CodecType == "video" {
			return &p.Streams[i]
		}
	}
	return nil
}

func (p *ProbeInfo) Audio() *StreamInfo {
	for i := range p.Streams {
		if p.Streams[i].CodecType == "audio" {
			return &p.Streams[i]
		}
	}
	return nil
}

func (p *ProbeInfo) HasSubtitles() bool {
	for i := range p.Streams {
		if p.Streams[i].CodecType == "subtitle" {
			return true
		}
	}
	return false
}

func (p *ProbeInfo) Duration() float64 {
	d, _ := strconv.ParseFloat(p.Format.Duration, 64)
	return d
}

func (s *StreamInfo) FPS() float64 {
	parts := strings.Split(s.AvgFPS, "/")
	if len(parts) != 2 {
		return 0
	}
	n, _ := strconv.ParseFloat(parts[0], 64)
	d, _ := strconv.ParseFloat(parts[1], 64)
	if d == 0 {
		return 0
	}
	return n / d
}

func probe(path string) (*ProbeInfo, error) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-print_format", "json", "-show_streams", "-show_format", path).Output()
	if err != nil {
		return nil, fmt.Errorf("ffprobe %s: %w", path, err)
	}
	var info ProbeInfo
	if err := json.Unmarshal(out, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// measureLoudness 用 ebur128 测整体响度, 返回 LUFS。
func measureLoudness(path string) (float64, error) {
	out, err := exec.Command("ffmpeg", "-hide_banner", "-nostats",
		"-i", path, "-af", "ebur128", "-f", "null", "-").CombinedOutput()
	if err != nil {
		return 0, fmt.Errorf("ebur128: %w", err)
	}
	lines := strings.Split(string(out), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := strings.TrimSpace(lines[i])
		if strings.HasPrefix(line, "I:") {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				return strconv.ParseFloat(fields[1], 64)
			}
		}
	}
	return 0, fmt.Errorf("未找到响度摘要")
}
