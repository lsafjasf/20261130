package adr

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
)

func WriteJSON(w io.Writer, report *Report) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

func WriteText(w io.Writer, report *Report) error {
	var b strings.Builder
	title := report.Title
	if title == "" {
		title = "（未命名项目）"
	}
	fmt.Fprintf(&b, "ADR 对齐报告  %s\n", title)
	fmt.Fprintf(&b, "fps=%s  timecode=%s", report.FPS, report.Timecode)
	if report.OldRevision != "" || report.CurrentRevision != "" {
		fmt.Fprintf(&b, "  old=%s  current=%s", emptyDash(report.OldRevision), emptyDash(report.CurrentRevision))
	}
	b.WriteString("\n")
	o := report.Options
	fmt.Fprintf(&b, "阈值: 台词一致≥%s  相关台词≥%s  口型覆盖≥%s  完整保留≥%s  删除保留<%s  重定时≤%s  边缘容差=%df\n",
		pct(o.KeepDialogue), pct(o.RelatedDialogue), pct(o.KeepLip),
		pct(o.KeepRetain), pct(o.DeleteRetain), pct(o.MaxScaleDelta), o.EdgeTolerance)
	fmt.Fprintf(&b, "\n汇总: 共 %d 条 / 仍可配音 %d / 需要改写 %d / 必须删掉 %d\n",
		report.Summary.Total, report.Summary.Dub, report.Summary.Rewrite, report.Summary.Delete)
	if len(report.Warnings) > 0 {
		b.WriteString("\n全局警告:\n")
		for _, warning := range report.Warnings {
			fmt.Fprintf(&b, "  ! %s\n", warning)
		}
	}
	for i := range report.Cues {
		b.WriteString("\n")
		writeCueText(&b, &report.Cues[i])
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func writeCueText(b *strings.Builder, c *CueResult) {
	fmt.Fprintf(b, "[%s] %s (%s)\n", c.CueID, c.StatusLabel, c.Status)
	fmt.Fprintf(b, "  角色: %s\n", c.Character)
	if c.Match != nil {
		fmt.Fprintf(b, "  镜头: %s  对齐方式=%s\n", matchDisplay(c.Match), methodLabel(c.Match.Method))
	}
	fmt.Fprintf(b, "  台词: 旧「%s」\n", c.OldLine)
	if c.CurrentLine != "" {
		fmt.Fprintf(b, "        新「%s」\n", c.CurrentLine)
	}
	if c.Dialogue != nil {
		if c.Dialogue.Known && c.Dialogue.Found {
			fmt.Fprintf(b, "        相似度 %s（相同=%t 相关=%t）\n",
				pct(c.Dialogue.Similarity), c.Dialogue.Same, c.Dialogue.Related)
			if !c.Dialogue.Same || len(c.Dialogue.Critical) > 0 {
				fmt.Fprintf(b, "        差异: %s\n", diffSummary(c.Dialogue.Diff, 80))
			}
		} else if c.Dialogue.Known {
			b.WriteString("        当前镜头没有该角色的台词\n")
		} else {
			b.WriteString("        当前镜头未提供台词数据\n")
		}
	}
	if s := c.Source; s != nil {
		fmt.Fprintf(b, "  旧 source: %s\n", rangeText(s.OldRange))
		if s.OldShotRange != nil {
			fmt.Fprintf(b, "  旧镜头:    %s\n", rangeText(*s.OldShotRange))
		}
		fmt.Fprintf(b, "  新镜头:    %s\n", rangeText(s.NewShotRange))
		fmt.Fprintf(b, "  对齐区间:  %s  保留 %s / 头裁 %df / 尾裁 %df\n",
			rangeText(s.AlignedRange), pct(s.RetainedRatio), s.HeadTrim, s.TailTrim)
		fmt.Fprintf(b, "  映射: %s  scale=%.3f  (Δ%s", s.Mapping, s.Scale, pct(s.ScaleDelta))
		if s.OldSourceID != "" || s.NewSourceID != "" {
			fmt.Fprintf(b, " / source %s->%s", emptyDash(s.OldSourceID), emptyDash(s.NewSourceID))
		}
		if s.SourceChanged {
			b.WriteString(" / 已变化")
		}
		b.WriteString(")\n")
	}
	if l := c.Lip; l != nil {
		if len(l.Old) > 0 {
			fmt.Fprintf(b, "  口型: 旧 %s\n", rangeListText(l.Old))
			fmt.Fprintf(b, "        映射 %s\n", rangeListText(l.Mapped))
		}
		if len(l.Current) > 0 {
			fmt.Fprintf(b, "        当前 %s\n", rangeListText(l.Current))
		}
		if l.Coverage != nil {
			fmt.Fprintf(b, "        覆盖 %s（可用 %df）\n", pct(*l.Coverage), l.UsableFrames)
		} else {
			b.WriteString("        覆盖率: 无法计算\n")
		}
	}
	b.WriteString("  依据:\n")
	for _, finding := range c.Findings {
		fmt.Fprintf(b, "    %s [%s] %s\n", severityMark(finding.Severity), finding.Code, finding.Message)
	}
	if c.SuggestedRange != nil {
		fmt.Fprintf(b, "  建议区间: %s\n", rangeText(*c.SuggestedRange))
	}
	if c.SuggestedText != "" && c.SuggestedText != c.OldLine {
		fmt.Fprintf(b, "  建议台词: 「%s」\n", c.SuggestedText)
	}
	fmt.Fprintf(b, "  处置: %s\n", c.Action)
}

func rangeText(r RangeView) string {
	return fmt.Sprintf("%s - %s (%df, %.3fs)", r.StartTC, r.EndTC, r.Frames, r.Seconds)
}

func rangeListText(rs []RangeView) string {
	parts := make([]string, len(rs))
	for i := range rs {
		parts[i] = fmt.Sprintf("%s-%s", rs[i].StartTC, rs[i].EndTC)
	}
	return strings.Join(parts, ", ")
}

func matchDisplay(m *MatchEvidence) string {
	var parts []string
	if m.Scene != "" || m.Shot != "" {
		parts = append(parts, strings.Trim(strings.TrimSpace(m.Scene)+"/"+strings.TrimSpace(m.Shot), "/"))
	}
	if m.ShotID != "" {
		parts = append(parts, m.ShotID)
	}
	if len(parts) == 0 {
		return "（未命名镜头）"
	}
	return strings.Join(parts, " ")
}

func severityMark(severity string) string {
	switch severity {
	case "ok":
		return "✓"
	case "warn":
		return "!"
	case "fail":
		return "✗"
	default:
		return "i"
	}
}

func emptyDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
