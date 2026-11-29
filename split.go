package reanchor

import "sort"

// detectSplit finds annotations whose [start, end) source range now spans more
// than one clip, or whose end landed in a different clip than its start.
func detectSplit(ann Annotation, clips []Clip) []Clip {
	if ann.End == nil || ann.Start.SourceID == "" || ann.End.SourceID == "" {
		return nil
	}
	startClips := coveringClips(ann.Start, clips)
	endClips := coveringClips(*ann.End, clips)
	if len(startClips) == 0 || len(endClips) == 0 {
		return nil
	}

	ids := map[string]struct{}{}
	for _, c := range startClips {
		ids[c.ID] = struct{}{}
	}
	crossed := false
	for _, c := range endClips {
		if _, ok := ids[c.ID]; !ok {
			crossed = true
		}
	}
	if !crossed {
		return nil
	}

	seen := map[string]struct{}{}
	out := make([]Clip, 0, len(startClips)+len(endClips))
	for _, c := range append(startClips, endClips...) {
		if _, ok := seen[c.ID]; ok {
			continue
		}
		seen[c.ID] = struct{}{}
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func coveringClips(a Anchor, clips []Clip) []Clip {
	var out []Clip
	for _, c := range clips {
		if a.SourceID != "" && c.SourceID == a.SourceID && c.ContainsSource(a.SourceFrame) {
			out = append(out, c)
		}
	}
	return out
}

// mergeSplit marks every candidate participating in the split so the UI can
// render both sides of the cut.
func mergeSplit(ann Annotation, candidates []Candidate, splitClips []Clip) []Candidate {
	splitIDs := map[string]struct{}{}
	for _, c := range splitClips {
		splitIDs[c.ID] = struct{}{}
	}
	out := make([]Candidate, 0, len(candidates)+len(splitClips))
	seen := map[string]struct{}{}
	for _, cand := range candidates {
		if _, ok := splitIDs[cand.ClipID]; ok {
			cand.IsSplit = true
			if clip, ok := clipByID(splitClips, cand.ClipID); ok {
				cand.Start = splitStartFrame(ann, clip)
			}
			cand.Reasons = append(cand.Reasons, "covers one side of the split annotation range")
		}
		seen[cand.ClipID] = struct{}{}
		out = append(out, cand)
	}
	for _, c := range splitClips {
		if _, ok := seen[c.ID]; ok {
			continue
		}
		out = append(out, Candidate{
			ClipID:  c.ID,
			Track:   c.Track,
			Start:   splitStartFrame(ann, c),
			Score:   WeightSourceExact,
			IsSplit: true,
			Signals: []Signal{{
				Code:    "source_exact",
				Message: "covers one side of the split annotation range",
				Weight:  WeightSourceExact,
			}},
			Reasons: []string{"covers one side of the split annotation range"},
		})
	}
	sortCandidates(out)
	return out
}

func clipByID(clips []Clip, id string) (Clip, bool) {
	for _, c := range clips {
		if c.ID == id {
			return c, true
		}
	}
	return Clip{}, false
}

// splitStartFrame maps the annotation endpoint that each side of the cut
// covers, clamping the inclusive boundary when an endpoint sits on a cut.
func splitStartFrame(ann Annotation, c Clip) Frame {
	if c.ContainsSource(ann.Start.SourceFrame) {
		return c.MapToTimeline(ann.Start.SourceFrame)
	}
	if ann.End != nil && c.SourceID == ann.End.SourceID &&
		ann.End.SourceFrame >= c.SourceIn && ann.End.SourceFrame <= c.SourceOut {
		source := ann.End.SourceFrame
		if source >= c.SourceOut {
			source = c.SourceOut - 1
		}
		return c.MapToTimeline(source)
	}
	return c.TimelineIn
}
