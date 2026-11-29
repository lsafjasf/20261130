package audit

import "fmt"

const (
	defaultMAE             = 0.02
	defaultChangedFraction = 0.05
)

// Analyze compares every adjacent stage pair. It never collapses the audit to a
// single boolean: callers get the full per-transition evidence, then the first
// transition with unrecoverable parameter loss is promoted to the headline.
func Analyze(m *Manifest) (*Report, error) {
	warnings, err := validateManifest(m)
	if err != nil {
		return nil, err
	}

	sourceMap := make(map[string]Source, len(m.Sources))
	for _, s := range m.Sources {
		sourceMap[s.ID] = s
	}
	stageRecords := make([][]RecordRef, len(m.Stages))
	for i := range m.Stages {
		stageRecords[i] = collectStageRecords(m.Stages[i])
	}
	th := thresholdOrDefault(m.Threshold)

	r := &Report{
		SchemaVersion: 1,
		Shot:          m.Shot,
		Warnings:      warnings,
	}
	for i := 1; i < len(m.Stages); i++ {
		r.Transitions = append(r.Transitions, compareStages(m, i, stageRecords, sourceMap, th))
	}
	summarize(r, m)
	r.Paths = buildPaths(m, r, sourceMap)
	return r, nil
}

func thresholdOrDefault(t Threshold) Threshold {
	if t.MAE <= 0 {
		t.MAE = defaultMAE
	}
	if t.ChangedFraction <= 0 {
		t.ChangedFraction = defaultChangedFraction
	}
	return t
}

func compareStages(m *Manifest, index int, stageRecords [][]RecordRef, sources map[string]Source, th Threshold) Transition {
	prev, cur := m.Stages[index-1], m.Stages[index]
	layerDiff := compareLayerStacks(prev, cur)
	sourceDiff := compareSources(prev, cur, sources)
	renderDiff := compareRenders(prev.Render, cur.Render, prev.ID, m, index, th)
	lost := compareRecords(prev, cur, index, stageRecords, m, sources)
	merge := MergeInfo{
		Detected:        layerDiff.CountReduced || layerDiff.ExplicitMerge,
		Explicit:        layerDiff.ExplicitMerge,
		CountReduced:    layerDiff.CountReduced,
		FlattenedLayers: flattenedLayers(cur),
	}
	t := Transition{
		Index:      index,
		FromStage:  prev.ID,
		ToStage:    cur.ID,
		Operation:  cur.Operation,
		At:         cur.At,
		LayerStack: layerDiff,
		Sources:    sourceDiff,
		Render:     renderDiff,
		Lost:       lost,
		Merge:      merge,
	}
	t.Verdict = classifyTransition(t)
	t.SilentLoss = merge.Detected && lost.ParameterCount > 0 && renderDiff.Status == "identical"
	return t
}

func classifyTransition(t Transition) string {
	if t.Merge.Detected {
		switch {
		case t.Lost.ParameterCount == 0:
			return VerdictMergeLossless
		case t.Lost.Unrecoverable == 0:
			return VerdictLossRecoverable
		default:
			return VerdictLossIrreversible
		}
	}
	if t.Lost.ParameterCount > 0 {
		if t.Lost.Unrecoverable == 0 {
			return VerdictLossRecoverable
		}
		return VerdictLossIrreversible
	}
	if len(t.Sources.Removed) > 0 || len(t.Sources.Added) > 0 {
		return VerdictSourceRebindOnly
	}
	if t.Render.Status == "changed" {
		return VerdictRenderChangedOnly
	}
	if len(t.Lost.Modified) > 0 {
		return VerdictStructuralChangeOnly
	}
	return VerdictLossless
}

func summarize(r *Report, m *Manifest) {
	s := &r.Summary
	s.StageCount = len(m.Stages)
	s.TransitionCount = len(r.Transitions)

	var firstMerge, firstIrreversible, firstLoss *Transition
	for i := range r.Transitions {
		t := &r.Transitions[i]
		if t.Merge.Detected {
			s.MergeCount++
		}
		if t.Lost.ParameterCount > 0 {
			s.LossEventCount++
			if firstLoss == nil {
				firstLoss = t
			}
		}
		if t.Lost.Unrecoverable > 0 && firstIrreversible == nil {
			firstIrreversible = t
		}
		if t.Merge.Detected && t.Lost.Unrecoverable > 0 && firstMerge == nil {
			firstMerge = t
		}
	}

	r.EarliestIrreversibleMerge = firstMerge
	r.EarliestIrreversibleLoss = firstIrreversible
	s.Irreversible = firstIrreversible != nil

	evidence := firstMerge
	if evidence == nil {
		evidence = firstIrreversible
	}
	if evidence == nil {
		evidence = firstLoss
	}
	if evidence != nil {
		s.LostMasks = len(evidence.Lost.Masks)
		s.LostStabilizers = len(evidence.Lost.Stabilizers)
		s.LostEffects = len(evidence.Lost.Effects)
		s.LostSourceBindings = len(evidence.Lost.SourceBindings)
		s.UnrecoverableParameters = evidence.Lost.Unrecoverable
		s.SilentLoss = evidence.SilentLoss
	}

	switch {
	case firstMerge != nil:
		s.Headline = fmt.Sprintf(
			"在 %s -> %s 发生首个不可逆合并：%d 层压成 %d 层，%d 个蒙版、%d 个稳定器、%d 个效果参数丢失，其中 %d 个参数不可恢复。",
			firstMerge.FromStage, firstMerge.ToStage,
			firstMerge.LayerStack.Before, firstMerge.LayerStack.After,
			len(firstMerge.Lost.Masks), len(firstMerge.Lost.Stabilizers), len(firstMerge.Lost.Effects),
			firstMerge.Lost.Unrecoverable)
	case firstIrreversible != nil:
		s.Headline = fmt.Sprintf(
			"在 %s -> %s 发生不可逆参数丢失，但没有检测到层数合并；%d 个参数不可恢复。",
			firstIrreversible.FromStage, firstIrreversible.ToStage,
			firstIrreversible.Lost.Unrecoverable)
	case firstLoss != nil:
		s.Headline = fmt.Sprintf(
			"检测到 %d 次参数丢失，但均可由工程快照、侧车或后续阶段恢复。",
			s.LossEventCount)
	default:
		s.Headline = "未发现不可逆合并或参数丢失。"
	}
}

func flattenedLayers(st Stage) []string {
	var out []string
	for _, l := range st.Layers {
		if len(l.FlattenedFrom) >= 2 {
			out = append(out, l.ID)
		}
	}
	return out
}
