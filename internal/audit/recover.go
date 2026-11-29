package audit

import (
	"fmt"
	"sort"
	"strings"
)

func buildPaths(m *Manifest, r *Report, sources map[string]Source) Paths {
	t := primaryFinding(r)
	if t == nil {
		return Paths{
			Preserve: PathPlan{
				Available: false,
				Limits:    []string{"没有检测到需要恢复的合并或参数丢失。"},
			},
			Redo: PathPlan{
				Available: false,
				Limits:    []string{"没有检测到需要重做的合并或参数丢失。"},
			},
		}
	}
	before := m.Stages[t.Index-1]
	after := m.Stages[t.Index]
	return Paths{
		Preserve: buildPreserve(t, before, after, m),
		Redo:     buildRedo(t, before, after, m, sources),
	}
}

func primaryFinding(r *Report) *Transition {
	if r.EarliestIrreversibleMerge != nil {
		return r.EarliestIrreversibleMerge
	}
	if r.EarliestIrreversibleLoss != nil {
		return r.EarliestIrreversibleLoss
	}
	for i := range r.Transitions {
		if r.Transitions[i].Lost.ParameterCount > 0 {
			return &r.Transitions[i]
		}
	}
	return nil
}

func buildPreserve(t *Transition, before, after Stage, m *Manifest) PathPlan {
	p := PathPlan{
		Basis: []string{"stage:" + before.ID, "stage:" + after.ID},
	}
	p.Steps = append(p.Steps, PathStep{
		Action: "rollback",
		Target: before.ID,
		Detail: "回到合并前阶段，先另存为新版本；不要覆盖当前已压平的工程。",
	})

	if before.Preserved != nil && before.Preserved.Project {
		target := before.Preserved.Path
		if target == "" {
			target = before.ID
		}
		detail := "打开合并前保留的工程快照"
		if before.Preserved.SHA256 != "" {
			detail += "，先核对 SHA-256 " + before.Preserved.SHA256
		}
		p.Steps = append(p.Steps, PathStep{Action: "open_preserved_project", Target: target, Detail: detail})
		p.Available = true
	}

	archives := recoveredArchives(t)
	for _, id := range sortedKeys(archives) {
		a := findArchive(m, id)
		detail := "从该归档恢复：" + strings.Join(archiveRecordLabels(archives[id]), "、")
		if a != nil && a.Path != "" {
			detail += "；路径 " + a.Path
		}
		p.Steps = append(p.Steps, PathStep{Action: "restore_archive", Target: id, Detail: detail})
		p.Available = true
	}

	if after.Render != nil && after.Render.SHA256 != "" {
		p.Steps = append(p.Steps, PathStep{
			Action: "freeze_reference",
			Target: after.ID,
			Detail: "保留压平渲染的 SHA-256 " + after.Render.SHA256 + " 作为画面对照，不把它当作可编辑层栈。",
		})
	}
	p.Steps = append(p.Steps, PathStep{
		Action: "disable_flatten",
		Target: after.Operation,
		Detail: "在回套/导出模板中关闭 Flatten、Consolidate 或 Bake 步骤，改为保留分层工程或嵌套合成。",
	})
	if removed := t.Sources.Removed; len(removed) > 0 {
		p.Steps = append(p.Steps, PathStep{
			Action: "relink_sources",
			Target: strings.Join(removed, ","),
			Detail: "重新链接合并前的原始输入源，不要继续引用压平后的中间渲染。",
		})
	}

	missing := unrecoverableRefs(t)
	for _, ref := range missing {
		p.Limits = append(p.Limits, "无法原地恢复 "+recordLabel(ref)+"：没有工程快照、侧车或后续阶段保留该参数。")
	}
	p.Complete = p.Available && len(missing) == 0
	if !p.Available {
		p.Limits = append(p.Limits, "没有可用的工程快照或参数侧车，保留路径不可执行；请走重做路径。")
	}
	return p
}

func buildRedo(t *Transition, before, after Stage, m *Manifest, sources map[string]Source) PathPlan {
	sourceIDs := referencedSources(before)
	p := PathPlan{
		Basis: append([]string{"stage:" + before.ID}, sourceIDs...),
	}
	p.Steps = append(p.Steps, PathStep{
		Action: "create_comp",
		Target: m.Shot.ID,
		Detail: fmt.Sprintf("按 %d..%d 帧、%s fps 新建合成；以 %s 的层栈为重建目标。",
			m.Shot.StartFrame, m.Shot.EndFrame, emptyAs(m.Shot.FrameRate, "原"), before.ID),
	})

	if len(sourceIDs) == 0 {
		p.Limits = append(p.Limits, "合并前阶段没有可重链的输入源；无法重建像素来源。")
	}
	usableSources := 0
	missingSources := 0
	for _, id := range sourceIDs {
		s, ok := sources[id]
		if !ok {
			p.Steps = append(p.Steps, PathStep{
				Action: "resolve_source",
				Target: id,
				Detail: "清单没有该源文件记录，需要人工找到原始片材后再重链。",
			})
			p.Limits = append(p.Limits, "输入源 "+id+" 未登记路径或哈希。")
			missingSources++
			continue
		}
		detail := "重链输入源 " + id
		if s.Path != "" {
			detail += "；路径 " + s.Path
		}
		if s.SHA256 != "" {
			detail += "；SHA-256 " + s.SHA256
		}
		p.Steps = append(p.Steps, PathStep{Action: "relink_source", Target: id, Detail: detail})
		if s.Path != "" || s.SHA256 != "" {
			usableSources++
		} else {
			missingSources++
			p.Limits = append(p.Limits, "输入源 "+id+" 没有可用路径或哈希，需要人工定位。")
		}
	}
	p.Available = usableSources > 0
	p.Complete = p.Available && missingSources == 0

	archives := recoveredArchives(t)
	for _, id := range sortedKeys(archives) {
		p.Steps = append(p.Steps, PathStep{
			Action: "restore_archive",
			Target: id,
			Detail: "先恢复可用的参数：" + strings.Join(archiveRecordLabels(archives[id]), "、"),
		})
	}

	if refs := unrecoverableByKind(t, "mask"); len(refs) > 0 {
		p.Steps = append(p.Steps, PathStep{
			Action: "rebuild_roto",
			Target: strings.Join(layerIDs(refs), ","),
			Detail: "按原始片材重做蒙版：" + strings.Join(recordLabels(refs), "、"),
		})
	}
	if refs := unrecoverableByKind(t, "stabilizer"); len(refs) > 0 {
		p.Steps = append(p.Steps, PathStep{
			Action: "retrack",
			Target: strings.Join(layerIDs(refs), ","),
			Detail: "重新跟踪并稳定：" + strings.Join(recordLabels(refs), "、"),
		})
	}
	if refs := unrecoverableByKind(t, "effect"); len(refs) > 0 {
		p.Steps = append(p.Steps, PathStep{
			Action: "rebuild_effects",
			Target: strings.Join(layerIDs(refs), ","),
			Detail: "按合并前顺序重建效果：" + strings.Join(recordLabels(refs), "、"),
		})
	}

	if after.Render != nil {
		detail := "用新工程对 " + after.ID + " 的渲染做逐帧比对"
		if after.Render.SHA256 != "" {
			detail += "，目标 SHA-256 " + after.Render.SHA256
		}
		if len(after.Render.FrameHashes) > 0 {
			detail += fmt.Sprintf("，或核对 %d 个逐帧哈希", len(after.Render.FrameHashes))
		}
		detail += "；首批帧不符就停止，不要继续套底。"
		p.Steps = append(p.Steps, PathStep{Action: "match_render", Target: after.ID, Detail: detail})
	}

	if unrecoverable := unrecoverableRefs(t); len(unrecoverable) > 0 {
		p.Limits = append(p.Limits, fmt.Sprintf("%d 个参数没有侧车，必须人工重做：%s。",
			len(unrecoverable), strings.Join(recordLabels(unrecoverable), "、")))
	}
	if len(archives) > 0 {
		p.Limits = append(p.Limits, "侧车只恢复它明确捕获的参数；其余蒙版/跟踪仍需重建。")
	}
	p.Limits = append(p.Limits, "渲染哈希一致只能证明画面接近，不能证明蒙版形状或跟踪参数等价。")
	return p
}

func recoveredArchives(t *Transition) map[string][]RecordRef {
	out := make(map[string][]RecordRef)
	for _, refs := range [][]RecordRef{t.Lost.Masks, t.Lost.Stabilizers, t.Lost.Effects, t.Lost.SourceBindings} {
		for _, ref := range refs {
			if strings.HasPrefix(ref.RecoveredBy, "archive:") {
				id := strings.TrimPrefix(ref.RecoveredBy, "archive:")
				out[id] = append(out[id], ref)
			}
		}
	}
	return out
}

func unrecoverableRefs(t *Transition) []RecordRef {
	var out []RecordRef
	for _, refs := range [][]RecordRef{t.Lost.Masks, t.Lost.Stabilizers, t.Lost.Effects} {
		for _, ref := range refs {
			if !ref.Recoverable {
				out = append(out, ref)
			}
		}
	}
	return out
}

func unrecoverableByKind(t *Transition, kind string) []RecordRef {
	var out []RecordRef
	for _, ref := range unrecoverableRefs(t) {
		if ref.Kind == kind {
			out = append(out, ref)
		}
	}
	return out
}

func recordLabels(refs []RecordRef) []string {
	out := make([]string, 0, len(refs))
	for _, ref := range refs {
		out = append(out, recordLabel(ref))
	}
	return out
}

func recordLabel(ref RecordRef) string {
	return ref.Kind + " " + ref.Layer + "/" + ref.ID
}

func layerIDs(refs []RecordRef) []string {
	var out []string
	for _, ref := range refs {
		out = append(out, ref.Layer)
	}
	return uniqueSorted(out)
}

func archiveRecordLabels(refs []RecordRef) []string {
	return recordLabels(refs)
}

func sortedKeys[T any](m map[string]T) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func findArchive(m *Manifest, id string) *Archive {
	for i := range m.Archives {
		if m.Archives[i].ID == id {
			return &m.Archives[i]
		}
	}
	return nil
}

func emptyAs(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
