package safeframe

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

// WriteJSON writes the full machine-readable report.
func WriteJSON(w io.Writer, report Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}

// WriteText writes a compact human-readable audit report in Chinese.
func WriteText(w io.Writer, report Report) error {
	header := fmt.Sprintf("现场监视器 overlay 烘焙审计  片段 %d  已烘焙 %d  干净 %d  待复核 %d\n",
		report.Summary.Clips, report.Summary.Baked, report.Summary.Clean,
		report.Summary.NeedsReview)
	if _, err := io.WriteString(w, header); err != nil {
		return err
	}
	if len(report.Affected) == 0 {
		_, err := io.WriteString(w, "受影响片段: 无\n")
		return err
	}
	if _, err := io.WriteString(w, "受影响片段:\n"); err != nil {
		return err
	}
	for _, clip := range report.Clips {
		if _, err := fmt.Fprintf(w, "  [%s] %s\n", verdictLabel(clip.Verdict), clip.ID); err != nil {
			return err
		}
		if len(clip.Reasons) > 0 {
			if _, err := fmt.Fprintf(w, "    证据: %s\n", joinReasons(clip.Reasons)); err != nil {
				return err
			}
		}
		for _, component := range clip.Components {
			if _, err := fmt.Fprintf(w,
				"    - %s: 代理=%t 原始=%t 稳定度=%.2f%% 持续率=%.2f%% 画面运动=%.2f%% 重叠=%.2f%%\n",
				component.Component,
				component.PresentProxy, component.PresentOriginal,
				component.Temporal.StableFraction*100,
				component.Temporal.PersistentFraction*100,
				component.Temporal.MotionFraction*100,
				component.OverlapFraction*100,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func verdictLabel(verdict Verdict) string {
	switch verdict {
	case VerdictBaked:
		return "BAKED"
	case VerdictReview:
		return "REVIEW"
	default:
		return "CLEAN"
	}
}

func joinReasons(reasons []Reason) string {
	parts := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		parts = append(parts, string(reason))
	}
	return strings.Join(parts, ", ")
}
