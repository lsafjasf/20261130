// Package fxsend implements an effect send whose routing point can move
// between pre-fader and post-fader without interrupting the sample stream
// feeding the effect.
//
// A routing change never mutates effect state. Instead the two physical
// taps (fader input and fader output) are cross-faded sample by sample, and
// the send gain is ramped so that the level actually arriving at the effect
// evolves continuously. Automation is evaluated per sample frame, which
// keeps both gain and switching time sample-accurate.
package fxsend

import (
	"sort"
)

// SendMode selects which tap feeds the effect.
type SendMode uint8

const (
	// PreFader taps the channel signal before the channel fader.
	PreFader SendMode = iota
	// PostFader taps the channel signal after the channel fader.
	PostFader
)

// GainPoint is a linear automation breakpoint for a gain control.
// Pos is the absolute sample frame at which Value is reached.
type GainPoint struct {
	Pos   int64
	Value float32
}

// ModePoint is a routing-mode change scheduled at an absolute sample frame.
type ModePoint struct {
	Pos  int64
	Mode SendMode
}

// Timeline holds the automation for one send. All positions are absolute
// sample frames from the start of processing.
type Timeline struct {
	// Fader automates the channel fader gain applied to the post-fader tap.
	Fader []GainPoint
	// Send automates the send amount applied after the pre/post mix.
	Send []GainPoint
	// Mode schedules pre-fader/post-fader routing changes.
	Mode []ModePoint
}

func normalizeGain(points []GainPoint) []GainPoint {
	out := append([]GainPoint(nil), points...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pos < out[j].Pos })
	return out
}

func normalizeMode(points []ModePoint) []ModePoint {
	out := append([]ModePoint(nil), points...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Pos < out[j].Pos })
	return out
}

// valueAt evaluates a piecewise-linear gain automation at frame pos.
// Before the first breakpoint the first value is held; after the last one
// the last value is held. A constant timeline returns fallback.
func valueAt(points []GainPoint, pos int64, fallback float32) float32 {
	if len(points) == 0 {
		return fallback
	}
	if pos <= points[0].Pos {
		return points[0].Value
	}
	last := points[len(points)-1]
	if pos >= last.Pos {
		return last.Value
	}
	// Fast path for sequential playback: callers usually advance one frame.
	i := sort.Search(len(points), func(i int) bool { return points[i].Pos >= pos })
	if i == 0 {
		return points[0].Value
	}
	a, b := points[i-1], points[i]
	if b.Pos == a.Pos {
		return b.Value
	}
	t := float32(pos-a.Pos) / float32(b.Pos-a.Pos)
	return a.Value + (b.Value-a.Value)*t
}

// modeAt reports the active routing mode at frame pos, along with whether
// the mode changes exactly on that frame and, if so, the new mode.
func modeAt(points []ModePoint, pos int64, fallback SendMode) (SendMode, bool, SendMode) {
	mode := fallback
	var changed bool
	var next SendMode
	for _, p := range points {
		if p.Pos > pos {
			break
		}
		if p.Pos == pos {
			changed = true
			next = p.Mode
		}
		mode = p.Mode
	}
	return mode, changed, next
}
