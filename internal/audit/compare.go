package audit

import (
	"fmt"
	"sort"
	"strings"
)

func collectStageRecords(st Stage) []RecordRef {
	var out []RecordRef
	for _, l := range st.Layers {
		out = append(out, collectLayerRecords(l)...)
	}
	return out
}

func collectLayerRecords(l Layer) []RecordRef {
	var out []RecordRef
	for i, m := range l.Masks {
		id := maskID(m, i)
		detail := "mask"
		if m.Kind != "" {
			detail += " (" + m.Kind + ")"
		}
		out = append(out, RecordRef{
			Kind:   "mask",
			Layer:  l.ID,
			ID:     id,
			Digest: maskFingerprint(m),
			Detail: detail,
		})
	}
	if l.Stabilizer != nil {
		detail := "stabilizer"
		if l.Stabilizer.Method != "" {
			detail += " (" + l.Stabilizer.Method + ")"
		}
		out = append(out, RecordRef{
			Kind:   "stabilizer",
			Layer:  l.ID,
			ID:     "stabilizer",
			Digest: stabilizerFingerprint(*l.Stabilizer),
			Detail: detail,
		})
	}
	for i, e := range l.Effects {
		id := effectID(e, i)
		detail := "effect"
		if e.Type != "" {
			detail += " (" + e.Type + ")"
		}
		out = append(out, RecordRef{
			Kind:   "effect",
			Layer:  l.ID,
			ID:     id,
			Digest: effectFingerprint(e),
			Detail: detail,
		})
	}
	if l.Source != "" {
		out = append(out, RecordRef{
			Kind:   "source",
			Layer:  l.ID,
			ID:     l.Source,
			Digest: sourceBindingFingerprint(l),
			Detail: sourceDetail(l),
		})
	}
	return out
}

func sourceDetail(l Layer) string {
	detail := "source " + l.Source
	if l.InFrame != 0 || l.OutFrame != 0 {
		detail += fmt.Sprintf(" [%d..%d]", l.InFrame, l.OutFrame)
	}
	if l.Retime != "" {
		detail += " retime " + l.Retime
	}
	return detail
}

func compareLayerStacks(prev, cur Stage) LayerStackDiff {
	d := LayerStackDiff{
		Before:        len(prev.Layers),
		After:         len(cur.Layers),
		CountReduced:  len(cur.Layers) < len(prev.Layers),
		FlattenedFrom: make(map[string][]string),
	}
	prevByID := make(map[string]Layer, len(prev.Layers))
	curByID := make(map[string]Layer, len(cur.Layers))
	for _, l := range prev.Layers {
		prevByID[l.ID] = l
	}
	for _, l := range cur.Layers {
		curByID[l.ID] = l
	}
	for _, l := range prev.Layers {
		if _, ok := curByID[l.ID]; !ok {
			d.Removed = append(d.Removed, layerSummary(l))
		}
	}
	for _, l := range cur.Layers {
		old, ok := prevByID[l.ID]
		if !ok {
			d.Added = append(d.Added, layerSummary(l))
			continue
		}
		if fields := changedLayerFields(old, l); len(fields) > 0 {
			d.Changed = append(d.Changed, LayerChange{
				ID:     l.ID,
				Fields: fields,
				Before: old.Source,
				After:  l.Source,
			})
		}
	}
	for _, l := range cur.Layers {
		from := append(append([]string(nil), l.FlattenedFrom...), l.MergedFrom...)
		from = uniqueSorted(from)
		if len(from) == 0 {
			continue
		}
		_, existed := prevByID[l.ID]
		consumed := 0
		for _, id := range from {
			if _, ok := prevByID[id]; ok {
				consumed++
			}
		}
		if len(from) >= 2 && (!existed || consumed >= 2) {
			d.FlattenedFrom[l.ID] = from
			d.ExplicitMerge = true
		}
	}
	if len(d.FlattenedFrom) == 0 {
		d.FlattenedFrom = nil
	}
	return d
}

func changedLayerFields(a, b Layer) []string {
	var fields []string
	if a.Kind != b.Kind {
		fields = append(fields, "kind")
	}
	if sourceBindingFingerprint(a) != sourceBindingFingerprint(b) {
		fields = append(fields, "source")
	}
	if maskSetFingerprint(a) != maskSetFingerprint(b) {
		fields = append(fields, "masks")
	}
	if stabilizerFingerprintPtr(a.Stabilizer) != stabilizerFingerprintPtr(b.Stabilizer) {
		fields = append(fields, "stabilizer")
	}
	if effectSetFingerprint(a) != effectSetFingerprint(b) {
		fields = append(fields, "effects")
	}
	if transformFingerprint(a.Transform) != transformFingerprint(b.Transform) {
		fields = append(fields, "transform")
	}
	if !floatPtrEqual(a.Opacity, b.Opacity) {
		fields = append(fields, "opacity")
	}
	if a.Blend != b.Blend {
		fields = append(fields, "blend")
	}
	if !boolPtrEqual(a.Enabled, b.Enabled) {
		fields = append(fields, "enabled")
	}
	return fields
}

func layerSummary(l Layer) LayerSummary {
	return LayerSummary{
		ID:            l.ID,
		Name:          l.Name,
		Kind:          l.Kind,
		Source:        l.Source,
		Masks:         len(l.Masks),
		Effects:       len(l.Effects),
		HasStabilizer: l.Stabilizer != nil,
	}
}

func maskSetFingerprint(l Layer) string {
	parts := make([]string, 0, len(l.Masks))
	for i, m := range l.Masks {
		parts = append(parts, maskID(m, i)+"="+maskFingerprint(m))
	}
	sort.Strings(parts)
	return digestValue(parts)
}

func effectSetFingerprint(l Layer) string {
	parts := make([]string, 0, len(l.Effects))
	for i, e := range l.Effects {
		parts = append(parts, effectID(e, i)+"="+effectFingerprint(e))
	}
	sort.Strings(parts)
	return digestValue(parts)
}

func stabilizerFingerprintPtr(s *Stabilizer) string {
	if s == nil {
		return ""
	}
	return stabilizerFingerprint(*s)
}

func floatPtrEqual(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func boolPtrEqual(a, b *bool) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func compareSources(prev, cur Stage, sources map[string]Source) SourceDiff {
	before := referencedSources(prev)
	after := referencedSources(cur)
	d := SourceDiff{
		Before:  before,
		After:   after,
		Removed: difference(before, after),
		Added:   difference(after, before),
	}
	for _, id := range d.Added {
		s, ok := sources[id]
		if ok && isIntermediateSource(s) {
			d.NewIntermediates = append(d.NewIntermediates, sourceSummary(s))
		}
	}
	seenMissing := map[string]bool{}
	for _, id := range append(append([]string(nil), before...), after...) {
		if _, ok := sources[id]; !ok && !seenMissing[id] {
			d.Missing = append(d.Missing, id)
			seenMissing[id] = true
		}
	}
	sort.Strings(d.Missing)
	return d
}

func referencedSources(st Stage) []string {
	var ids []string
	for _, l := range st.Layers {
		if l.Source != "" {
			ids = append(ids, l.Source)
		}
	}
	return uniqueSorted(ids)
}

func sourceSummary(s Source) SourceSummary {
	return SourceSummary{
		ID:          s.ID,
		Kind:        sourceKind(s),
		Path:        s.Path,
		SHA256:      s.SHA256,
		DerivedFrom: sortedCopy(s.DerivedFrom),
	}
}

func difference(a, b []string) []string {
	set := make(map[string]bool, len(b))
	for _, v := range b {
		set[v] = true
	}
	var out []string
	for _, v := range a {
		if !set[v] {
			out = append(out, v)
		}
	}
	sort.Strings(out)
	return out
}

func compareRenders(before, after *Render, prevStageID string, m *Manifest, index int, th Threshold) RenderDiff {
	d := RenderDiff{}
	if before == nil || after == nil {
		d.Status = "unknown"
		d.Reason = "one or both stages have no render fingerprint"
		return d
	}
	d.BeforeSHA, d.AfterSHA = before.SHA256, after.SHA256
	d.BeforeFrames, d.AfterFrames = len(before.FrameHashes), len(after.FrameHashes)
	d.MAE, d.ChangedFraction = after.MAE, after.ChangedFraction
	if before.SHA256 != "" && before.SHA256 == after.SHA256 {
		d.Status = "identical"
		d.Reason = "sha256 match"
		return d
	}
	if len(before.FrameHashes) > 0 && len(after.FrameHashes) > 0 && equalStrings(before.FrameHashes, after.FrameHashes) {
		d.Status = "identical"
		d.Reason = "per-frame hashes match"
		if before.SHA256 != after.SHA256 {
			d.Reason += "; container hash differs"
		}
		return d
	}
	if after.ComparedTo != "" && (after.ComparedTo == prevStageID || priorRender(m, index, after.ComparedTo) != nil) {
		ref := after.ComparedTo
		switch strings.ToLower(after.Verdict) {
		case "identical":
			d.Status = "identical"
			d.Reason = "declared identical against " + ref
			return d
		case "visually_equivalent", "equivalent":
			if renderWithinThreshold(after, th) {
				d.Status = "visually_equivalent"
				d.Reason = "measured against " + ref + " within threshold"
				return d
			}
			d.Status = "changed"
			d.Reason = "declared equivalent but measurements exceed threshold"
			return d
		case "changed":
			d.Status = "changed"
			d.Reason = "declared changed against " + prevStageID
			return d
		}
	}
	if before.SHA256 != "" && after.SHA256 != "" {
		d.Status = "changed"
		d.Reason = "sha256 differs"
		return d
	}
	d.Status = "unknown"
	d.Reason = "no comparable render evidence"
	return d
}

func priorRender(m *Manifest, index int, id string) *Render {
	for i := 0; i < index; i++ {
		if m.Stages[i].ID == id {
			return m.Stages[i].Render
		}
	}
	return nil
}

func renderWithinThreshold(r *Render, th Threshold) bool {
	if r.MAE == nil || r.ChangedFraction == nil {
		return false
	}
	return *r.MAE <= th.MAE && *r.ChangedFraction <= th.ChangedFraction
}
