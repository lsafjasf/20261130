package reanchor

import "fmt"

// decide applies the conservative resolution policy and fills the result.
func decide(result *Result, ann Annotation, clips []Clip, candidates []Candidate,
	cfg Config, trace *[]string) {

	if split := detectSplit(ann, clips); split != nil {
		result.Status = StatusAmbiguous
		result.Candidates = mergeSplit(ann, candidates, split)
		result.Warnings = append(result.Warnings,
			"annotation range crosses a cut after the edit; candidate clips per side are returned instead of snapping")
		*trace = append(*trace, "decision: range spans multiple clips -> ambiguous(split)")
		return
	}

	if len(candidates) == 0 {
		result.Status = StatusUnmatched
		result.Candidates = nearMissByContent(ann, clips, cfg)
		if len(result.Candidates) == 0 {
			result.Warnings = append(result.Warnings,
				"no clip matches the source range or content fingerprint; the source may have been removed")
		} else {
			result.Warnings = append(result.Warnings,
				"source range missing; candidates are content-only near misses and must be confirmed manually")
		}
		*trace = append(*trace, "decision: no source/content evidence -> unmatched")
		return
	}

	top := candidates[0]
	hasSource := hasSignal(top, "source_exact")

	switch {
	case !hasSource:
		// No clip covers the original source range anymore. Content-only
		// evidence is never auto-snapped: surface it as unmatched near misses.
		result.Status = StatusUnmatched
		result.Candidates = candidates
		result.Warnings = append(result.Warnings,
			"source range absent from new timeline; content candidates are near misses requiring manual confirmation")
		*trace = append(*trace, "decision: no source coverage -> unmatched(near_miss)")

	case len(top.Conflicts) > 0 && hasSource:
		result.Status = StatusAmbiguous
		result.Candidates = candidates
		result.Warnings = append(result.Warnings,
			"source range and content fingerprint disagree; candidates retained for manual review")
		*trace = append(*trace, "decision: source/content conflict -> ambiguous(conflict)")

	case len(candidates) > 1 && candidates[1].Score >= top.Score-cfg.AmbiguityGap && hasSource:
		result.Status = StatusAmbiguous
		result.Candidates = candidates
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("top candidates tie within %.2f (likely re-used source material); no silent snap", cfg.AmbiguityGap))
		*trace = append(*trace, "decision: tied source candidates -> ambiguous(tie)")

	case top.Score < cfg.MinResolveScore:
		result.Status = StatusAmbiguous
		result.Candidates = candidates
		result.Warnings = append(result.Warnings,
			fmt.Sprintf("best candidate score %.3f below resolve threshold %.2f", top.Score, cfg.MinResolveScore))
		*trace = append(*trace, "decision: evidence below threshold -> ambiguous(low_confidence)")

	default:
		placement := &Placement{
			ClipID: top.ClipID,
			Track:  top.Track,
			Start:  top.Start,
			End:    mapEndFrame(ann, clips, top.ClipID),
		}
		result.Status = StatusResolved
		result.Placement = placement
		result.Candidates = candidates
		*trace = append(*trace, fmt.Sprintf(
			"decision: unique source match on %s at timeline frame %d (score %.3f)",
			placement.ClipID, placement.Start, top.Score))
	}

	pruneWeak(result, cfg)
}

// nearMissByContent surfaces content matches when the source range itself has
// disappeared (e.g. the clip was deleted and the footage re-imported).
func nearMissByContent(ann Annotation, clips []Clip, cfg Config) []Candidate {
	out := make([]Candidate, 0)
	for _, clip := range clips {
		cand, match := evaluate(clip, ann.Start, cfg)
		if match != ContentExact && match != ContentPerceptual {
			continue
		}
		cand.Reasons = append(cand.Reasons,
			"source range not found in new timeline; ranked by content fingerprint only")
		out = append(out, cand)
	}
	sortCandidates(out)
	return out
}

func mapEndFrame(ann Annotation, clips []Clip, startClipID string) Frame {
	if ann.End == nil {
		return 0
	}
	for _, c := range clips {
		if c.ID == startClipID && c.SourceID == ann.End.SourceID &&
			c.ContainsSource(ann.End.SourceFrame) {
			return c.MapToTimeline(ann.End.SourceFrame)
		}
	}
	return 0
}

func hasSignal(c Candidate, code string) bool {
	for _, s := range c.Signals {
		if s.Code == code {
			return true
		}
	}
	return false
}

func hasAnySignal(c Candidate, codes ...string) bool {
	want := map[string]struct{}{}
	for _, code := range codes {
		want[code] = struct{}{}
	}
	for _, s := range c.Signals {
		if _, ok := want[s.Code]; ok {
			return true
		}
	}
	return false
}

// pruneWeak drops noise candidates that cannot credibly be picked, while
// always retaining at least the best one.
func pruneWeak(result *Result, cfg Config) {
	if len(result.Candidates) <= 1 {
		return
	}
	kept := make([]Candidate, 0, len(result.Candidates))
	for _, cand := range result.Candidates {
		if cand.Score >= cfg.MinNearMissScore || cand.IsSplit || len(cand.Conflicts) > 0 {
			kept = append(kept, cand)
		}
	}
	if len(kept) == 0 {
		kept = result.Candidates[:1]
	}
	result.Candidates = kept
}
