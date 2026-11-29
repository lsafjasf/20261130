package audit

import (
	"sort"
	"strings"
)

func recordKey(r RecordRef) string {
	switch r.Kind {
	case "mask":
		return maskKey(r.Layer, r.ID)
	case "stabilizer":
		return stabKey(r.Layer)
	case "effect":
		return effectKey(r.Layer, r.ID)
	case "source":
		return sourceKey(r.Layer, r.ID)
	default:
		return r.Kind + "|" + r.Layer + "|" + r.ID
	}
}

func compareRecords(prev, cur Stage, curIndex int, stageRecords [][]RecordRef, m *Manifest, sources map[string]Source) LostRecords {
	var lost LostRecords
	prevRefs := stageRecords[curIndex-1]
	curRefs := stageRecords[curIndex]
	curByKey := make(map[string]RecordRef, len(curRefs))
	curByKindID := make(map[string][]RecordRef, len(curRefs))
	curSources := make(map[string]bool)
	for _, ref := range curRefs {
		curByKey[recordKey(ref)] = ref
		curByKindID[ref.Kind+"|"+ref.ID] = append(curByKindID[ref.Kind+"|"+ref.ID], ref)
		if ref.Kind == "source" {
			curSources[ref.ID] = true
		}
	}

	for _, ref := range prevRefs {
		if exact, ok := curByKey[recordKey(ref)]; ok {
			if exact.Digest != ref.Digest {
				lost.Modified = append(lost.Modified, recordChange(ref, exact))
			}
			continue
		}
		if ref.Kind == "source" {
			if curSources[ref.ID] {
				continue
			}
			ref.Recoverable, ref.RecoveredBy = recoverSource(ref, prev, curIndex, stageRecords, m, sources)
			lost.SourceBindings = append(lost.SourceBindings, ref)
			continue
		}
		candidates := curByKindID[ref.Kind+"|"+ref.ID]
		moved := false
		for _, cand := range candidates {
			if cand.Digest == ref.Digest {
				moved = true
				break
			}
		}
		if moved {
			continue
		}
		if len(candidates) > 0 {
			lost.Modified = append(lost.Modified, recordChange(ref, candidates[0]))
			continue
		}
		ref.Recoverable, ref.RecoveredBy = recoverParameter(ref, prev, curIndex, stageRecords, m)
		switch ref.Kind {
		case "mask":
			lost.Masks = append(lost.Masks, ref)
		case "stabilizer":
			lost.Stabilizers = append(lost.Stabilizers, ref)
		case "effect":
			lost.Effects = append(lost.Effects, ref)
		}
	}

	lost.ParameterCount = len(lost.Masks) + len(lost.Stabilizers) + len(lost.Effects)
	for _, refs := range [][]RecordRef{lost.Masks, lost.Stabilizers, lost.Effects} {
		for _, ref := range refs {
			if ref.Recoverable {
				lost.RecoverableCount++
			}
		}
	}
	lost.Unrecoverable = lost.ParameterCount - lost.RecoverableCount
	sortRecordRefs(lost.Masks)
	sortRecordRefs(lost.Stabilizers)
	sortRecordRefs(lost.Effects)
	sortRecordRefs(lost.SourceBindings)
	sort.Slice(lost.Modified, func(i, j int) bool {
		a, b := lost.Modified[i], lost.Modified[j]
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Layer != b.Layer {
			return a.Layer < b.Layer
		}
		return a.ID < b.ID
	})
	return lost
}

func sortRecordRefs(refs []RecordRef) {
	sort.Slice(refs, func(i, j int) bool {
		if refs[i].Layer != refs[j].Layer {
			return refs[i].Layer < refs[j].Layer
		}
		return refs[i].ID < refs[j].ID
	})
}

func recordChange(before, after RecordRef) RecordChange {
	return RecordChange{
		Kind:         before.Kind,
		Layer:        before.Layer,
		ID:           before.ID,
		BeforeDigest: before.Digest,
		AfterDigest:  after.Digest,
	}
}

func recoverParameter(ref RecordRef, prev Stage, curIndex int, stageRecords [][]RecordRef, m *Manifest) (bool, string) {
	if prev.Preserved != nil && prev.Preserved.Project {
		return true, "preserved:" + prev.ID
	}
	category := captureCategory(ref.Kind)
	for _, a := range m.Archives {
		if a.Stage == prev.ID {
			if len(a.Captures) == 0 && isProjectArchive(a.Kind) {
				return true, "archive:" + a.ID
			}
			if containsFold(a.Captures, category) || containsFold(a.Captures, "layers") {
				return true, "archive:" + a.ID
			}
		}
		if archiveHasRecord(a, ref) {
			return true, "archive:" + a.ID
		}
	}
	for j := curIndex + 1; j < len(stageRecords); j++ {
		if stageHasRecord(stageRecords[j], ref) {
			return true, "later-stage:" + m.Stages[j].ID
		}
	}
	return false, ""
}

func recoverSource(ref RecordRef, prev Stage, curIndex int, stageRecords [][]RecordRef, m *Manifest, sources map[string]Source) (bool, string) {
	for _, a := range m.Archives {
		if a.Stage == prev.ID && (containsFold(a.Captures, "sources") || containsFold(a.Captures, "layers")) {
			return true, "archive:" + a.ID
		}
		if archiveHasRecord(a, ref) {
			return true, "archive:" + a.ID
		}
	}
	for j := curIndex + 1; j < len(stageRecords); j++ {
		if stageHasRecord(stageRecords[j], ref) {
			return true, "later-stage:" + m.Stages[j].ID
		}
	}
	if _, ok := sources[ref.ID]; ok {
		return true, "source:" + ref.ID
	}
	return false, ""
}

func stageHasRecord(refs []RecordRef, want RecordRef) bool {
	for _, ref := range refs {
		if ref.Kind != want.Kind {
			continue
		}
		if ref.ID != want.ID {
			continue
		}
		if want.Kind == "source" || ref.Digest == want.Digest {
			return true
		}
	}
	return false
}

func archiveHasRecord(a Archive, want RecordRef) bool {
	for _, l := range a.Layers {
		if stageHasRecord(collectLayerRecords(l), want) {
			return true
		}
	}
	return false
}

func captureCategory(kind string) string {
	switch kind {
	case "mask":
		return "masks"
	case "stabilizer":
		return "stabilizer"
	case "effect":
		return "effects"
	case "source":
		return "sources"
	default:
		return "layers"
	}
}

func isProjectArchive(kind string) bool {
	switch strings.ToLower(kind) {
	case "project_snapshot", "project", "autosave", "comp_project":
		return true
	}
	return false
}

func containsFold(list []string, want string) bool {
	for _, v := range list {
		if strings.EqualFold(v, want) {
			return true
		}
	}
	return false
}
