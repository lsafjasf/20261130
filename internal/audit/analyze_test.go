package audit

import "testing"

func findFinding(r Report, p string, v Verdict, start float64) *Finding {
	for i := range r.Findings {
		f := &r.Findings[i]
		if f.Parameter == p && f.Verdict == v && f.Start == start {
			return f
		}
	}
	return nil
}

func constSamples(t0, t1, step, focal, focus float64, motor int) []Sample {
	var out []Sample
	for t := t0; t <= t1; t += step {
		out = append(out, Sample{Time: t, FocalLengthMM: focal, FocusDistanceM: focus, MotorPosition: motor})
	}
	return out
}

func constFF(t0, t1, step, focus float64) []FollowFocusEntry {
	var out []FollowFocusEntry
	for t := t0; t <= t1; t += step {
		out = append(out, FollowFocusEntry{Time: t, FocusDistanceM: focus})
	}
	return out
}

func TestCarriedOverAcrossCut(t *testing.T) {
	samples := constSamples(0, 60, 5, 35, 2.5, 1200)
	cuts := []Cut{{Time: 30}}
	ff := constFF(30, 60, 2, 1.2)
	r := Analyze(samples, cuts, ff, DefaultConfig())

	if findFinding(r, ParamFocusDistance, CarriedOver, 30) == nil {
		t.Errorf("expected carried_over focus_distance_m at t=30, got %+v", r.Findings)
	}
	if findFinding(r, ParamFocalLength, NeedsReview, 30) == nil {
		t.Errorf("expected needs_review focal_length_mm at t=30, got %+v", r.Findings)
	}
	if findFinding(r, ParamMotorPosition, NeedsReview, 30) == nil {
		t.Errorf("expected needs_review motor_position at t=30, got %+v", r.Findings)
	}
}

func TestCleanSwapAtCut(t *testing.T) {
	samples := constSamples(0, 25, 5, 35, 2.5, 1200)
	samples = append(samples, constSamples(30, 60, 5, 50, 1.2, 800)...)
	cuts := []Cut{{Time: 30}}
	ff := constFF(0, 60, 2, 1.2)
	// Before the cut the camera truly was at 2.5m; make the log agree there.
	for i := range ff {
		if ff[i].Time < 30 {
			ff[i].FocusDistanceM = 2.5
		}
	}
	r := Analyze(samples, cuts, ff, DefaultConfig())
	if len(r.Findings) != 0 {
		t.Errorf("expected no findings, got %+v", r.Findings)
	}
}

func TestUnprovenWithoutFollowFocus(t *testing.T) {
	samples := constSamples(0, 60, 5, 35, 2.5, 1200)
	cuts := []Cut{{Time: 30}}
	r := Analyze(samples, cuts, nil, DefaultConfig())
	f := findFinding(r, ParamFocusDistance, NeedsReview, 30)
	if f == nil {
		t.Fatalf("expected needs_review focus_distance_m at t=30, got %+v", r.Findings)
	}
	if findFinding(r, ParamFocusDistance, CarriedOver, 30) != nil {
		t.Errorf("must not claim carried_over without follow-focus evidence")
	}
}

func TestMidSegmentJumpContradictedByLog(t *testing.T) {
	samples := constSamples(0, 40, 5, 50, 1.2, 800)
	for i := range samples {
		if samples[i].Time >= 20 {
			samples[i].FocusDistanceM = 4.0
		}
	}
	ff := constFF(0, 40, 2, 1.2)
	r := Analyze(samples, nil, ff, DefaultConfig())
	if findFinding(r, ParamFocusDistance, Mismatched, 15) == nil {
		t.Errorf("expected mismatched focus_distance_m at t=15..20, got %+v", r.Findings)
	}
}

func TestRealFocusPullIsNotFlagged(t *testing.T) {
	samples := constSamples(0, 40, 5, 50, 1.2, 800)
	for i := range samples {
		if samples[i].Time >= 20 {
			samples[i].FocusDistanceM = 4.0
			samples[i].MotorPosition = 300
		}
	}
	ff := constFF(0, 18, 2, 1.2)
	ff = append(ff, constFF(20, 40, 2, 4.0)...)
	r := Analyze(samples, nil, ff, DefaultConfig())
	if len(r.Findings) != 0 {
		t.Errorf("expected no findings for a real focus pull, got %+v", r.Findings)
	}
}

func TestMotorResetImpliesStaleFocalLength(t *testing.T) {
	samples := constSamples(0, 25, 5, 35, 2.5, 1200)
	samples = append(samples, constSamples(30, 60, 5, 35, 2.5, 400)...)
	cuts := []Cut{{Time: 30}}
	ff := constFF(0, 60, 2, 2.5)
	r := Analyze(samples, cuts, ff, DefaultConfig())
	if findFinding(r, ParamFocalLength, CarriedOver, 30) == nil {
		t.Errorf("expected carried_over focal_length_mm at t=30, got %+v", r.Findings)
	}
}

func TestSystematicOffset(t *testing.T) {
	var samples []Sample
	for t := 0.0; t <= 40; t += 5 {
		samples = append(samples, Sample{Time: t, FocalLengthMM: 50, FocusDistanceM: 2 + t/40, MotorPosition: 800})
	}
	var ff []FollowFocusEntry
	for t := 0.0; t <= 40; t += 2 {
		ff = append(ff, FollowFocusEntry{Time: t, FocusDistanceM: 1 + t/80})
	}
	r := Analyze(samples, nil, ff, DefaultConfig())
	if findFinding(r, ParamFocusDistance, Mismatched, 0) == nil {
		t.Errorf("expected mismatched focus_distance_m for systematic offset, got %+v", r.Findings)
	}
}
