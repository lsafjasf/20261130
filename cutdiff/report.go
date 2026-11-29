package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

type ProxyDiff struct {
	Aspect   string `json:"方面"`
	Proxy    string `json:"审片版"`
	Master   string `json:"母版"`
	Handling string `json:"处理方式"`
}

type TimeRange struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type EditorialDiff struct {
	Kind       string     `json:"类型"`  // 切点/字幕/画面/声音
	Side       string     `json:"缺失方"` // 母版缺失 / 审片版缺失 / 不一致
	ProxyTime  float64    `json:"审片版时间,omitempty"`
	MasterTime float64    `json:"母版时间,omitempty"`
	Range      *TimeRange `json:"区间,omitempty"`
	Detail     string     `json:"说明"`
}

type Report struct {
	ProxyPath  string          `json:"proxy"`
	MasterPath string          `json:"master"`
	Ref        RefSpec         `json:"公共参考"`
	ProxyDiffs []ProxyDiff     `json:"代理差异"`
	Editorial  []EditorialDiff `json:"真实剪辑差异"`
	AlignScore float64         `json:"对齐置信度"`
	Stats      map[string]int  `json:"统计"`
}

type RefSpec struct {
	FPS        float64 `json:"分析帧率"`
	FrameSize  string  `json:"分析帧尺寸"`
	Color      string  `json:"色彩处理"`
	SampleRate int     `json:"音频采样率"`
	TargetLUFS float64 `json:"目标响度LUFS"`
}

func (r *Report) WriteJSON(path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func (r *Report) PrintSummary(w io.Writer) {
	fmt.Fprintf(w, "== 公共参考 ==\n")
	fmt.Fprintf(w, "画面: %s @ %.2ffps, %s | 音频: %dHz 归一至 %.1f LUFS\n",
		r.Ref.FrameSize, r.Ref.FPS, r.Ref.Color, r.Ref.SampleRate, r.Ref.TargetLUFS)
	fmt.Fprintf(w, "对齐置信度: %.2f\n\n", r.AlignScore)
	fmt.Fprintf(w, "== 代理差异(已归一, 非剪辑问题) ==\n")
	for _, d := range r.ProxyDiffs {
		fmt.Fprintf(w, "  [%s] 审片版=%s 母版=%s -> %s\n", d.Aspect, d.Proxy, d.Master, d.Handling)
	}
	fmt.Fprintf(w, "\n== 真实剪辑差异(需人工复核) ==\n")
	if len(r.Editorial) == 0 {
		fmt.Fprintf(w, "  无\n")
	}
	for _, d := range r.Editorial {
		loc := ""
		if d.Range != nil {
			loc = fmt.Sprintf(" 区间 %.2f-%.2fs", d.Range.Start, d.Range.End)
		} else {
			loc = fmt.Sprintf(" 审片版 %.2fs / 母版 %.2fs", d.ProxyTime, d.MasterTime)
		}
		fmt.Fprintf(w, "  [%s][%s]%s %s\n", d.Kind, d.Side, loc, d.Detail)
	}
}
