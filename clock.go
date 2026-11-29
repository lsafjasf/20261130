package main

import "time"

// TimeSource provides monotonic wall-clock seconds.
type TimeSource interface {
	Now() float64
}

// wallSource backs TimeSource with the real monotonic clock.
type wallSource struct {
	start time.Time
}

func newWallSource() *wallSource { return &wallSource{start: time.Now()} }

func (w *wallSource) Now() float64 { return time.Since(w.start).Seconds() }

// manualSource is a deterministic TimeSource for simulation and tests.
type manualSource struct{ t float64 }

func (m *manualSource) Now() float64      { return m.t }
func (m *manualSource) Advance(d float64) { m.t += d }

// AudioClock is the live program-sound timeline. It runs at a fixed
// rate of 1.0 against wall time and is never re-timed or offset.
type AudioClock struct {
	src  TimeSource
	zero float64
}

func NewAudioClock(src TimeSource) *AudioClock {
	return &AudioClock{src: src, zero: src.Now()}
}

// Position returns the live audio timeline position in seconds.
func (a *AudioClock) Position() float64 { return a.src.Now() - a.zero }

// VideoClock tracks the slo-mo server's position on the shared program
// timeline. The position is advanced exclusively by integrating the
// playback rate; no positional offset is ever applied, so any rate
// error shows up as visible drift instead of being masked.
type VideoClock struct {
	src     TimeSource
	pos     float64
	rate    float64
	last    float64
	profile *Profile
	profT0  float64
	profPos float64
}

func NewVideoClock(src TimeSource, startPos, rate float64) *VideoClock {
	return &VideoClock{src: src, pos: startPos, rate: rate, last: src.Now()}
}

// Position returns the current program-time position of the video.
func (v *VideoClock) Position() float64 {
	now := v.src.Now()
	if v.profile != nil {
		dt := now - v.profT0
		if dt < v.profile.Dur {
			return v.profPos + v.profile.Advance(dt)
		}
		v.pos = v.profPos + v.profile.Advance(v.profile.Dur)
		v.rate = v.profile.R1
		v.last = now
		v.profile = nil
		return v.pos
	}
	v.pos += v.rate * (now - v.last)
	v.last = now
	return v.pos
}

// Rate returns the instantaneous playback rate.
func (v *VideoClock) Rate() float64 {
	if v.profile != nil {
		if dt := v.src.Now() - v.profT0; dt < v.profile.Dur {
			return v.profile.RateAt(dt)
		}
		return v.profile.R1
	}
	return v.rate
}

// SetRate switches to a new constant rate, folding elapsed time first.
func (v *VideoClock) SetRate(r float64) {
	v.pos = v.Position()
	v.last = v.src.Now()
	v.rate = r
	v.profile = nil
}

// StartProfile begins a shaped rate ramp (used for cut-out).
func (v *VideoClock) StartProfile(p Profile) {
	v.pos = v.Position()
	v.last = v.src.Now()
	v.profile = &p
	v.profT0 = v.last
	v.profPos = v.pos
	v.rate = p.R0
}
