package fan

import (
	"fmt"
	"io"
	"strings"
)

// WriteText emits a compact operator-facing report. JSON remains the primary
// interchange format and contains all harmonic frequencies.
func WriteText(w io.Writer, report Report) error {
	if _, err := fmt.Fprintf(w, "输入: %s\n", report.Input); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "时长: %.3f s  采样率: %d Hz  帧/步长: %.1f/%.1f ms\n",
		report.DurationS, report.SampleRate, report.FrameMS, report.HopMS); err != nil {
		return err
	}
	if report.Fan.Detected {
		if _, err := fmt.Fprintf(w, "风扇: 基频 %.1f Hz，叶片通过周期 %.1f ms，稳速=%t\n",
			report.Fan.FundamentalHz, report.Fan.BladePassPeriodMS, report.Fan.StableSpeed); err != nil {
			return err
		}
		if report.Fan.RPMPeriodS > 0 {
			if _, err := fmt.Fprintf(w, "转速调制: 周期 %.3f s，置信度 %.2f\n",
				report.Fan.RPMPeriodS, report.Fan.RPMPeriodConf); err != nil {
				return err
			}
		}
		if len(report.Fan.EstimatedRPM) == 2 {
			if _, err := fmt.Fprintf(w, "估算转速: %.0f..%.0f RPM（按 %d 片叶片）\n",
				report.Fan.EstimatedRPM[0], report.Fan.EstimatedRPM[1], report.Fan.Blades); err != nil {
				return err
			}
		}
	} else if _, err := fmt.Fprintln(w, "风扇: 未检测到稳定谐波列"); err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "底噪: %.1f..%.1f dBFS，变化 %.1f dB，AGC 型=%t\n\n",
		report.AGC.NoiseFloorMinDB, report.AGC.NoiseFloorMaxDB,
		report.AGC.NoiseFloorRangeDB, report.AGC.LikeRamp); err != nil {
		return err
	}

	if _, err := fmt.Fprintf(w, "句子边界（%d）:\n", len(report.Sentences)); err != nil {
		return err
	}
	for i, sentence := range report.Sentences {
		if _, err := fmt.Fprintf(w, "  %02d  %.3f..%.3f s  保护后 %.3f..%.3f s  置信度 %.2f\n",
			i+1, sentence.StartS, sentence.EndS, sentence.PaddedStartS,
			sentence.PaddedEndS, sentence.Confidence); err != nil {
			return err
		}
	}

	if _, err := fmt.Fprintf(w, "\n分段建议（%d）:\n", len(report.Suggestions)); err != nil {
		return err
	}
	for i, rec := range report.Suggestions {
		if _, err := fmt.Fprintf(w, "  %02d  %.3f..%.3f s  %-28s 置信度 %.2f  底噪 %.1f dBFS\n",
			i+1, rec.StartS, rec.EndS, rec.Action, rec.Confidence, rec.NoiseFloorDB); err != nil {
			return err
		}
		if len(rec.HarmonicsHz) > 0 {
			values := make([]string, 0, min(8, len(rec.HarmonicsHz)))
			for _, hz := range rec.HarmonicsHz[:min(8, len(rec.HarmonicsHz))] {
				values = append(values, fmt.Sprintf("%.1f", hz))
			}
			more := ""
			if len(rec.HarmonicsHz) > 8 {
				more = " ..."
			}
			if _, err := fmt.Fprintf(w, "      陷波 %.1f dB / Q %.1f  谐波: %s Hz%s\n",
				rec.NotchDepthDB, rec.NotchQ, strings.Join(values, ", "), more); err != nil {
				return err
			}
		}
		if rec.PreserveEdges {
			if _, err := fmt.Fprintf(w, "      保留句首句尾 %d ms，对白重合 %.0f%%\n",
				rec.EdgeGuardMS, 100*rec.SpeechOverlapRatio); err != nil {
				return err
			}
		}
	}
	if len(report.Warnings) > 0 {
		if _, err := fmt.Fprintln(w, "\n注意:"); err != nil {
			return err
		}
		for _, warning := range report.Warnings {
			if _, err := fmt.Fprintf(w, "  - %s\n", warning); err != nil {
				return err
			}
		}
	}
	return nil
}
