package reanchor

// Reanchor migrates annotations written against oldTL onto newTL.
//
// Matching never silently snaps: whenever evidence points at more than one
// clip, contradicts itself, or crosses a cut, the annotation comes back as
// ambiguous with its full ranked candidate list.
func Reanchor(oldTL, newTL Timeline, records []AnnotationRecord, cfg Config) ReanchorReport {
	cfg.withDefaults()
	oldIndex := clipIndex(oldTL)
	fps := newTL.FPS
	if fps <= 0 {
		fps = oldTL.FPS
	}

	report := ReanchorReport{
		OldRevision: oldTL.Revision,
		NewRevision: newTL.Revision,
		FPS:         fps,
		Results:     make([]Result, 0, len(records)),
	}

	for _, record := range records {
		ann := record.Annotation
		trace := make([]string, 0, 4)
		ann.Start = enrichAnchor(ann.Start, oldIndex, &trace)
		if ann.End != nil {
			enriched := enrichAnchor(*ann.End, oldIndex, &trace)
			ann.End = &enriched
		}

		result := Result{
			AnnotationID: ann.ID,
			Original:     record.Raw,
			Annotation:   ann,
		}

		candidates := buildCandidates(ann, newTL.Clips, cfg)
		decide(&result, ann, newTL.Clips, candidates, cfg, &trace)

		result.Trace = trace
		report.Results = append(report.Results, result)
		switch result.Status {
		case StatusResolved:
			report.Resolved++
		case StatusAmbiguous:
			report.Ambiguous++
		default:
			report.Unmatched++
		}
	}

	return report
}

// buildCandidates evaluates every new clip against the annotation and keeps
// those carrying any usable evidence.
func buildCandidates(ann Annotation, clips []Clip, cfg Config) []Candidate {
	candidates := make([]Candidate, 0, len(clips))
	for _, clip := range clips {
		cand, match := evaluate(clip, ann.Start, cfg)
		if cand.Score <= 0 && match != ContentExact && match != ContentPerceptual {
			continue
		}
		candidates = append(candidates, cand)
	}
	sortCandidates(candidates)
	return candidates
}
