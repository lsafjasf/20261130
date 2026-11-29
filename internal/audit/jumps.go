package audit

import "fmt"

// checkSegmentJumps looks for parameter jumps inside a segment (away from cut
// boundaries). A jump the follow-focus log does not corroborate is a
// mismatch; without log coverage it stays a manual-review candidate.
func checkSegmentJumps(seg Segment, ff []FollowFocusEntry, cfg Config) []Finding {
	var out []Finding
	for i := 1; i < len(seg.Samples); i++ {
		prev, cur := seg.Samples[i-1], seg.Samples[i]
		if nearBoundary(seg, cur.Time, cfg.CutWindowS) {
			continue
		}
		out = append(out, checkFocusJump(prev, cur, ff, cfg)...)
		out = append(out, checkFocalJump(prev, cur, cfg)...)
		out = append(out, checkMotorJump(prev, cur, cfg)...)
	}
	return out
}

func nearBoundary(seg Segment, t, window float64) bool {
	if t-seg.Start <= window {
		return true
	}
	return seg.End >= 0 && seg.End-t <= window
}

func checkFocusJump(prev, cur Sample, ff []FollowFocusEntry, cfg Config) []Finding {
	if approxEqRel(prev.FocusDistanceM, cur.FocusDistanceM, cfg.FocusRelTol) {
		return nil
	}
	window := 2 * cfg.AlignWindowS
	after := ffBetween(ff, cur.Time, cur.Time+window)
	f := Finding{
		Parameter: ParamFocusDistance,
		Start:     prev.Time,
		End:       cur.Time,
	}
	if len(after) == 0 {
		f.Verdict = NeedsReview
		f.Detail = fmt.Sprintf("focus distance jumped %.3gm -> %.3gm at %.3fs with no follow-focus coverage",
			prev.FocusDistanceM, cur.FocusDistanceM, cur.Time)
		return []Finding{f}
	}
	vals := make([]float64, 0, len(after))
	for _, e := range after {
		vals = append(vals, e.FocusDistanceM)
	}
	med := median(vals)
	if approxEqRel(med, cur.FocusDistanceM, cfg.FocusRelTol) {
		return nil // real focus pull, mirrored by the log
	}
	f.Verdict = Mismatched
	f.Detail = fmt.Sprintf("focus distance jumped %.3gm -> %.3gm at %.3fs but follow-focus log stays near %.3gm",
		prev.FocusDistanceM, cur.FocusDistanceM, cur.Time, med)
	f.Evidence = []string{fmt.Sprintf("follow_focus_median=%.3fm", med)}
	return []Finding{f}
}

func checkFocalJump(prev, cur Sample, cfg Config) []Finding {
	if abs(prev.FocalLengthMM-cur.FocalLengthMM) <= cfg.FocalAbsTolMM {
		return nil
	}
	if prev.MotorPosition != cur.MotorPosition {
		return nil // focal length and motor moved together: consistent zoom/focus action
	}
	return []Finding{{
		Parameter: ParamFocalLength,
		Verdict:   NeedsReview,
		Start:     prev.Time,
		End:       cur.Time,
		Detail: fmt.Sprintf("focal length jumped %.3gmm -> %.3gmm at %.3fs mid-segment with motor position unchanged (%d)",
			prev.FocalLengthMM, cur.FocalLengthMM, cur.Time, cur.MotorPosition),
	}}
}

func checkMotorJump(prev, cur Sample, cfg Config) []Finding {
	if prev.MotorPosition == cur.MotorPosition {
		return nil
	}
	if abs(prev.FocalLengthMM-cur.FocalLengthMM) > cfg.FocalAbsTolMM ||
		!approxEqRel(prev.FocusDistanceM, cur.FocusDistanceM, cfg.FocusRelTol) {
		return nil // motor moved together with another parameter: consistent action
	}
	return []Finding{{
		Parameter: ParamMotorPosition,
		Verdict:   NeedsReview,
		Start:     prev.Time,
		End:       cur.Time,
		Detail: fmt.Sprintf("motor position jumped %d -> %d at %.3fs mid-segment while focal length and focus distance stayed constant",
			prev.MotorPosition, cur.MotorPosition, cur.Time),
	}}
}

// checkSystematicOffset flags segments where metadata focus distance
// consistently disagrees with the follow-focus log (wrong unit, scale, or a
// mismatched lens profile), even when neither side jumps.
func checkSystematicOffset(seg Segment, ff []FollowFocusEntry, cfg Config) []Finding {
	if segFocusConstant(seg, cfg) {
		return nil // constant-stale values are handled by the cross-cut check
	}
	paired, disagree := 0, 0
	var sumMeta, sumFF float64
	for _, s := range seg.Samples {
		near := ffBetween(ff, s.Time-cfg.AlignWindowS, s.Time+cfg.AlignWindowS)
		if len(near) == 0 {
			continue
		}
		vals := make([]float64, 0, len(near))
		for _, e := range near {
			vals = append(vals, e.FocusDistanceM)
		}
		med := median(vals)
		paired++
		sumMeta += s.FocusDistanceM
		sumFF += med
		if !approxEqRel(med, s.FocusDistanceM, cfg.FocusRelTol) {
			disagree++
		}
	}
	if paired < cfg.MinPairs || disagree*5 < paired*4 { // need >=80% disagreement
		return nil
	}
	return []Finding{{
		Parameter: ParamFocusDistance,
		Verdict:   Mismatched,
		Start:     seg.Start,
		End:       seg.End,
		Detail: fmt.Sprintf("focus distance disagrees with follow-focus log on %d/%d paired points in segment %d (mean metadata %.3gm vs log %.3gm)",
			disagree, paired, seg.Index, sumMeta/float64(paired), sumFF/float64(paired)),
	}}
}

func segFocusConstant(seg Segment, cfg Config) bool {
	for i := 1; i < len(seg.Samples); i++ {
		if !approxEqRel(seg.Samples[i-1].FocusDistanceM, seg.Samples[i].FocusDistanceM, cfg.FocusRelTol) {
			return false
		}
	}
	return true
}
