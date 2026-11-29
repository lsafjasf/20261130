package main

import (
	"errors"
	"math"
)

// Profile is a trapezoidal playback-rate ramp over Dur wall-clock
// seconds: accelerate from R0 to PeakRate with slope Accel, hold, then
// decelerate to R1. It degenerates to a triangle when there is no
// hold phase. The rate difference between video and live audio is
// reconciled explicitly by shaping this curve, never by offsets.
type Profile struct {
	R0       float64
	R1       float64
	PeakRate float64
	Accel    float64
	Dur      float64
}

func (p Profile) split() (tUp, tHold, tDown float64) {
	tUp = (p.PeakRate - p.R0) / p.Accel
	tDown = (p.PeakRate - p.R1) / p.Accel
	tHold = p.Dur - tUp - tDown
	if tHold < 0 {
		tHold = 0
	}
	return tUp, tHold, tDown
}

// RateAt returns the playback rate t wall-seconds into the profile.
func (p Profile) RateAt(t float64) float64 {
	tUp, tHold, tDown := p.split()
	switch {
	case t <= 0:
		return p.R0
	case t < tUp:
		return p.R0 + p.Accel*t
	case t < tUp+tHold:
		return p.PeakRate
	case t < tUp+tHold+tDown:
		return p.PeakRate - p.Accel*(t-tUp-tHold)
	default:
		return p.R1
	}
}

// Advance returns the program-time advance after t wall-seconds,
// i.e. the integral of RateAt over [0, t].
func (p Profile) Advance(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t > p.Dur {
		t = p.Dur
	}
	tUp, tHold, _ := p.split()
	upFull := p.R0*tUp + 0.5*p.Accel*tUp*tUp
	switch {
	case t <= tUp:
		return p.R0*t + 0.5*p.Accel*t*t
	case t <= tUp+tHold:
		return upFull + p.PeakRate*(t-tUp)
	default:
		s := t - tUp - tHold
		return upFull + p.PeakRate*tHold + p.PeakRate*s - 0.5*p.Accel*s*s
	}
}

// SolveRamp finds the trapezoidal rate profile that covers `advance`
// program-seconds in exactly `dur` wall-seconds, starting at rate r0,
// ending at rate r1, with |dRate/dt| <= accel and rate <= maxRate.
// It returns an error when the constraints make the target unreachable.
func SolveRamp(advance, dur, r0, r1, accel, maxRate float64) (Profile, error) {
	if dur <= 0 || accel <= 0 || maxRate <= 0 {
		return Profile{}, errors.New("ramp: non-positive dur, accel or maxRate")
	}
	lo := math.Max(r0, r1)
	hi := math.Min(maxRate, (accel*dur+r0+r1)/2)
	if hi < lo {
		return Profile{}, errors.New("ramp: dur too short to move between endpoint rates")
	}
	build := func(peak float64) Profile {
		return Profile{R0: r0, R1: r1, PeakRate: peak, Accel: accel, Dur: dur}
	}
	if build(lo).Advance(dur) > advance {
		return Profile{}, errors.New("ramp: window too long for the required advance")
	}
	if build(hi).Advance(dur) < advance {
		return Profile{}, errors.New("ramp: window too short for the required advance")
	}
	for i := 0; i < 80; i++ {
		mid := 0.5 * (lo + hi)
		if build(mid).Advance(dur) < advance {
			lo = mid
		} else {
			hi = mid
		}
	}
	return build(0.5 * (lo + hi)), nil
}
