package audit

import (
	"fmt"
	"strings"
)

// FormatText renders the same evidence as the JSON report for a quick terminal
// read. The JSON form remains the authoritative machine-readable output.
func FormatText(r *Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "VFX 回套审计  %s\n", emptyAs(r.Shot.ID, "(未命名镜头)"))
	if r.Shot.FrameRate != "" {
		fmt.Fprintf(&b, "镜头范围: %d..%d 帧 @ %s fps\n", r.Shot.StartFrame, r.Shot.EndFrame, r.Shot.FrameRate)
	}
	fmt.Fprintf(&b, "阶段 %d | 转场 %d | 合并 %d | 参数丢失事件 %d\n",
		r.Summary.StageCount, r.Summary.TransitionCount, r.Summary.MergeCount, r.Summary.LossEventCount)
	fmt.Fprintf(&b, "结论: %s\n", r.Summary.Headline)
	if r.Summary.SilentLoss {
		b.WriteString("警告: 合并前后渲染指纹一致，属于静默丢失，不能只看画面是否通过。\n")
	}

	b.WriteString("\n== 转场比较 ==\n")
	if len(r.Transitions) == 0 {
		b.WriteString("没有可比较的相邻阶段。\n")
	}
	for i := range r.Transitions {
		writeTransition(&b, &r.Transitions[i])
	}

	b.WriteString("\n== 最早不可逆合并点 ==\n")
	if r.EarliestIrreversibleMerge == nil {
		if r.EarliestIrreversibleLoss != nil {
			b.WriteString("未检测到层数合并；但存在不可逆参数丢失。\n")
		} else {
			b.WriteString("未发现不可逆合并。\n")
		}
	} else {
		t := r.EarliestIrreversibleMerge
		fmt.Fprintf(&b, "%s -> %s（操作 %s，阶段索引 %d）\n",
			t.FromStage, t.ToStage, emptyAs(t.Operation, "未标注"), t.Index)
		fmt.Fprintf(&b, "层栈 %d -> %d；输入源 %s -> %s；渲染 %s。\n",
			t.LayerStack.Before, t.LayerStack.After,
			emptyAs(strings.Join(t.Sources.Before, ", "), "(无)"),
			emptyAs(strings.Join(t.Sources.After, ", "), "(无)"),
			renderStatusText(t.Render.Status))
		fmt.Fprintf(&b, "不可恢复参数 %d 个；%s\n", t.Lost.Unrecoverable, lostSummary(t))
	}

	writePath(&b, "保留路径", r.Paths.Preserve)
	writePath(&b, "重做路径", r.Paths.Redo)

	if len(r.Warnings) > 0 {
		b.WriteString("\n== 清单告警 ==\n")
		for _, w := range r.Warnings {
			fmt.Fprintf(&b, "- %s\n", w)
		}
	}
	return b.String()
}

func writeTransition(b *strings.Builder, t *Transition) {
	fmt.Fprintf(b, "\n[%d] %s -> %s  操作: %s\n", t.Index, t.FromStage, t.ToStage, emptyAs(t.Operation, "未标注"))
	fmt.Fprintf(b, "  层栈: %d -> %d；移除 %d，新增 %d，改动 %d",
		t.LayerStack.Before, t.LayerStack.After,
		len(t.LayerStack.Removed), len(t.LayerStack.Added), len(t.LayerStack.Changed))
	if t.Merge.Detected {
		b.WriteString("；合并")
		if t.Merge.Explicit {
			b.WriteString("（显式 flattened_from）")
		} else if t.Merge.CountReduced {
			b.WriteString("（层数下降）")
		}
	}
	b.WriteString("\n")
	fmt.Fprintf(b, "  输入源: %s -> %s\n",
		emptyAs(strings.Join(t.Sources.Before, ", "), "(无)"),
		emptyAs(strings.Join(t.Sources.After, ", "), "(无)"))
	if len(t.Sources.NewIntermediates) > 0 {
		fmt.Fprintf(b, "  新增中间源: %s\n", sourceLabels(t.Sources.NewIntermediates))
	}
	fmt.Fprintf(b, "  渲染: %s", renderStatusText(t.Render.Status))
	if t.Render.Reason != "" {
		fmt.Fprintf(b, "（%s）", t.Render.Reason)
	}
	b.WriteString("\n")
	fmt.Fprintf(b, "  丢失: 蒙版 %d / 稳定器 %d / 效果 %d / 源绑定 %d；不可恢复参数 %d\n",
		len(t.Lost.Masks), len(t.Lost.Stabilizers), len(t.Lost.Effects),
		len(t.Lost.SourceBindings), t.Lost.Unrecoverable)
	if t.SilentLoss {
		b.WriteString("  静默丢失: 是\n")
	}
	writeLostRefs(b, "蒙版", t.Lost.Masks)
	writeLostRefs(b, "稳定器", t.Lost.Stabilizers)
	writeLostRefs(b, "效果", t.Lost.Effects)
	writeLostRefs(b, "源绑定", t.Lost.SourceBindings)
	if len(t.Lost.Modified) > 0 {
		fmt.Fprintf(b, "  参数被改写: %d 个（不计入丢失，但需人工确认）\n", len(t.Lost.Modified))
	}
	fmt.Fprintf(b, "  判定: %s\n", verdictText(t.Verdict))
}

func writeLostRefs(b *strings.Builder, label string, refs []RecordRef) {
	if len(refs) == 0 {
		return
	}
	const max = 8
	b.WriteString("    " + label + ": ")
	parts := make([]string, 0, minInt(len(refs), max))
	for i, ref := range refs {
		if i >= max {
			break
		}
		state := "不可恢复"
		if ref.Recoverable {
			state = "可恢复 " + emptyAs(ref.RecoveredBy, "")
		}
		parts = append(parts, fmt.Sprintf("%s/%s [%s]", ref.Layer, ref.ID, state))
	}
	b.WriteString(strings.Join(parts, "，"))
	if len(refs) > max {
		fmt.Fprintf(b, "，另 %d 个", len(refs)-max)
	}
	b.WriteString("\n")
}

func writePath(b *strings.Builder, title string, p PathPlan) {
	fmt.Fprintf(b, "\n== %s ==\n", title)
	if !p.Available {
		b.WriteString("不可执行\n")
	} else if p.Complete {
		b.WriteString("可执行（所需输入齐全）\n")
	} else {
		b.WriteString("部分可执行（需补做或找回缺失输入）\n")
	}
	if len(p.Basis) > 0 {
		fmt.Fprintf(b, "依据: %s\n", strings.Join(p.Basis, ", "))
	}
	for i, step := range p.Steps {
		fmt.Fprintf(b, "  %d. %s", i+1, step.Action)
		if step.Target != "" {
			fmt.Fprintf(b, " @ %s", step.Target)
		}
		if step.Detail != "" {
			fmt.Fprintf(b, ": %s", step.Detail)
		}
		b.WriteString("\n")
	}
	for _, limit := range p.Limits {
		fmt.Fprintf(b, "  限制: %s\n", limit)
	}
}

func renderStatusText(status string) string {
	switch status {
	case "identical":
		return "一致"
	case "visually_equivalent":
		return "视觉等价"
	case "changed":
		return "已变化"
	default:
		return "未知"
	}
}

func verdictText(v string) string {
	switch v {
	case VerdictLossless:
		return "无损失"
	case VerdictMergeLossless:
		return "有合并但无参数丢失"
	case VerdictLossRecoverable:
		return "有参数丢失但可恢复"
	case VerdictLossIrreversible:
		return "不可逆参数丢失"
	case VerdictSourceRebindOnly:
		return "仅输入源切换"
	case VerdictRenderChangedOnly:
		return "仅渲染结果变化"
	case VerdictStructuralChangeOnly:
		return "仅结构变化"
	default:
		return v
	}
}

func lostSummary(t *Transition) string {
	var parts []string
	if n := len(t.Lost.Masks); n > 0 {
		parts = append(parts, fmt.Sprintf("蒙版 %d", n))
	}
	if n := len(t.Lost.Stabilizers); n > 0 {
		parts = append(parts, fmt.Sprintf("稳定器 %d", n))
	}
	if n := len(t.Lost.Effects); n > 0 {
		parts = append(parts, fmt.Sprintf("效果 %d", n))
	}
	if len(parts) == 0 {
		return "没有参数丢失。"
	}
	return "丢失 " + strings.Join(parts, "、") + "。"
}

func sourceLabels(refs []SourceSummary) string {
	var parts []string
	for _, s := range refs {
		parts = append(parts, s.ID+" ["+s.Kind+"]")
	}
	return strings.Join(parts, ", ")
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
