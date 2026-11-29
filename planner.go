package main

import "errors"

// SentenceTrack holds sentence-end boundaries on the live audio
// timeline (program-time seconds, ascending). Cutting out exactly on
// a boundary keeps the on-air sentence continuous.
type SentenceTrack struct {
	Bounds []float64
}

// IsBoundary reports whether t coincides with a sentence boundary.
func (s SentenceTrack) IsBoundary(t float64) bool {
	const eps = 1e-9
	for _, b := range s.Bounds {
		if b > t+eps {
			return false
		}
		if b >= t-eps {
			return true
		}
	}
	return false
}

// CutPlan is a scheduled cut-out: the video rate ramp to run and the
// live-timeline instant (a sentence boundary) at which the video
// rejoins the program exactly.
type CutPlan struct {
	CutAt   float64
	Profile Profile
}

// Planner computes cut-out ramps constrained by the slo-mo server's
// rate limits.
type Planner struct {
	MaxRate float64
	Accel   float64
	MinDur  float64
}

// PlanCutout picks the earliest sentence boundary at which a feasible
// ramp lands the video exactly on the live timeline. `lag` is how far
// the video trails the live audio, `r0` the current playback rate.
// The audio clock itself is never touched: the video must close the
// gap at up to MaxRate while the audio keeps running at 1.0x, so the
// ramp needs at least lag/(MaxRate-1) seconds of wall time.
func (p Planner) PlanCutout(now, lag, r0 float64, track SentenceTrack) (CutPlan, error) {
	if lag < 0 {
		return CutPlan{}, errors.New("planner: video ahead of live, cannot cut out")
	}
	for _, b := range track.Bounds {
		d := b - now
		if d < p.MinDur {
			continue
		}
		// While the ramp runs for d wall-seconds the live audio
		// advances d more seconds, so the video must cover lag+d.
		prof, err := SolveRamp(lag+d, d, r0, 1.0, p.Accel, p.MaxRate)
		if err != nil {
			continue
		}
		return CutPlan{CutAt: b, Profile: prof}, nil
	}
	return CutPlan{}, errors.New("planner: no feasible sentence boundary")
}
