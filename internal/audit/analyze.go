package audit

import (
	"fmt"
	"sort"
)

// Analyze runs the full audit and returns a report.
func Analyze(samples []Sample, cuts []Cut, ff []FollowFocusEntry, cfg Config) Report {
	segments := buildSegments(samples, cuts)
	var findings []Finding
	findings = append(findings, checkCuts(samples, cuts, ff, cfg)...)
	for i := range segments {
		findings = append(findings, checkSegmentJumps(segments[i], ff, cfg)...)
		findings = append(findings, checkSystematicOffset(segments[i], ff, cfg)...)
	}
	sort.Slice(findings, func(i, j int) bool {
		if findings[i].Start != findings[j].Start {
			return findings[i].Start < findings[j].Start
		}
		return findings[i].Parameter < findings[j].Parameter
	})
	summary := map[Verdict]int{CarriedOver: 0, Mismatched: 0, NeedsReview: 0}
	for _, f := range findings {
		summary[f.Verdict]++
	}
	return Report{Segments: segments, Findings: findings, Summary: summary}
}

func buildSegments(samples []Sample, cuts []Cut) []Segment {
	bounds := []float64{0}
	for _, c := range cuts {
		if c.Time > bounds[len(bounds)-1] {
			bounds = append(bounds, c.Time)
		}
	}
	segments := make([]Segment, 0, len(bounds))
	for i, b := range bounds {
		end := -1.0
		if i+1 < len(bounds) {
			end = bounds[i+1]
		}
		seg := Segment{Index: i, Start: b, End: end}
		for _, s := range samples {
			if s.Time < b {
				continue
			}
			if end >= 0 && s.Time >= end {
				continue
			}
			seg.Samples = append(seg.Samples, s)
		}
		segments = append(segments, seg)
	}
	return segments
}

func lastSampleBefore(samples []Sample, t float64) (Sample, bool) {
	for i := len(samples) - 1; i >= 0; i-- {
		if samples[i].Time < t {
			return samples[i], true
		}
	}
	return Sample{}, false
}

func firstSampleAtOrAfter(samples []Sample, t float64) (Sample, bool) {
	for _, s := range samples {
		if s.Time >= t {
			return s, true
		}
	}
	return Sample{}, false
}

func ffBetween(ff []FollowFocusEntry, lo, hi float64) []FollowFocusEntry {
	var out []FollowFocusEntry
	for _, e := range ff {
		if e.Time >= lo && e.Time <= hi {
			out = append(out, e)
		}
	}
	return out
}

// checkCuts flags parameters that stay constant across a cut. A lens swap is
// only plausible at a cut, so a constant value there is a carry-over
// candidate; the follow-focus log decides whether it is provable.
func checkCuts(samples []Sample, cuts []Cut, ff []FollowFocusEntry, cfg Config) []Finding {
	var out []Finding
	for _, c := range cuts {
		before, okB := lastSampleBefore(samples, c.Time)
		after, okA := firstSampleAtOrAfter(samples, c.Time)
		if !okB || !okA {
			continue
		}
		focalSame := abs(before.FocalLengthMM-after.FocalLengthMM) <= cfg.FocalAbsTolMM
		motorSame := before.MotorPosition == after.MotorPosition
		focusSame := approxEqRel(before.FocusDistanceM, after.FocusDistanceM, cfg.FocusRelTol)

		focusStale := false
		if focusSame {
			window := ffBetween(ff, c.Time, c.Time+2*cfg.CutWindowS)
			if len(window) > 0 {
				vals := make([]float64, 0, len(window))
				for _, e := range window {
					vals = append(vals, e.FocusDistanceM)
				}
				med := median(vals)
				if !approxEqRel(med, after.FocusDistanceM, cfg.FocusRelTol) {
					focusStale = true
					out = append(out, Finding{
						Parameter: ParamFocusDistance,
						Verdict:   CarriedOver,
						Start:     c.Time,
						End:       c.Time + 2*cfg.CutWindowS,
						Detail: fmt.Sprintf("focus distance %.3gm kept across cut at %.3fs, but follow-focus log reads %.3gm",
							after.FocusDistanceM, c.Time, med),
						Evidence: []string{fmt.Sprintf("cut@%.3fs", c.Time), fmt.Sprintf("follow_focus_median=%.3fm", med)},
					})
				}
			} else {
				out = append(out, Finding{
					Parameter: ParamFocusDistance,
					Verdict:   NeedsReview,
					Start:     c.Time,
					End:       c.Time,
					Detail: fmt.Sprintf("focus distance %.3gm unchanged across cut at %.3fs; no follow-focus coverage to confirm or clear it",
						after.FocusDistanceM, c.Time),
				})
			}
		}

		// A motor reset without a focal-length change (or vice versa) is
		// direct metadata-internal evidence of a swap that left one field stale.
		switch {
		case !motorSame && focalSame:
			out = append(out, Finding{
				Parameter: ParamFocalLength,
				Verdict:   CarriedOver,
				Start:     c.Time,
				End:       c.Time,
				Detail: fmt.Sprintf("focal length %.3gmm kept across cut at %.3fs while motor position reset %d -> %d",
					after.FocalLengthMM, c.Time, before.MotorPosition, after.MotorPosition),
				Evidence: []string{fmt.Sprintf("motor_position %d->%d", before.MotorPosition, after.MotorPosition)},
			})
		case motorSame && !focalSame:
			out = append(out, Finding{
				Parameter: ParamMotorPosition,
				Verdict:   CarriedOver,
				Start:     c.Time,
				End:       c.Time,
				Detail: fmt.Sprintf("motor position %d kept across cut at %.3fs while focal length changed %.3gmm -> %.3gmm",
					after.MotorPosition, c.Time, before.FocalLengthMM, after.FocalLengthMM),
				Evidence: []string{fmt.Sprintf("focal_length %.3g->%.3gmm", before.FocalLengthMM, after.FocalLengthMM)},
			})
		case motorSame && focalSame && focusStale:
			// Whole parameter block survived the cut and focus is proven stale:
			// the other two fields are suspect but not independently provable.
			for _, p := range []string{ParamFocalLength, ParamMotorPosition} {
				out = append(out, Finding{
					Parameter: p,
					Verdict:   NeedsReview,
					Start:     c.Time,
					End:       c.Time,
					Detail:    fmt.Sprintf("%s unchanged across cut at %.3fs where focus distance is proven stale", p, c.Time),
				})
			}
		}
	}
	return out
}

func abs(f float64) float64 {
	if f < 0 {
		return -f
	}
	return f
}
