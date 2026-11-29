package focusio

import "math"

// PullEvent is one focus-pull entry recorded by the focus puller.
// Distances are in meters; +Inf means the infinity target.
type PullEvent struct {
	ID           string
	TimeSeconds  float64
	FromDistance float64
	ToDistance   float64
	HasFrom      bool
}

// Frame is one per-frame camera metadata row.
// FocusMark is the discrete lens distance-step index, or -1 when missing.
type Frame struct {
	Number         int
	TimeSeconds    float64
	FocusMark      int
	FocalLengthMM  float64
	HasFocalLength bool
}

// Mark describes one discrete distance step of the lens.
// DistanceM may be +Inf for the infinity mark.
type Mark struct {
	Index            int
	DistanceM        float64
	Label            string
	ExpectedFocalMM  float64
	FocalToleranceMM float64
}

// LensSpec is the calibrated step table of the lens used on the shoot.
type LensSpec struct {
	Name               string
	Marks              []Mark
	DefaultToleranceMM float64
}

// MarkByIndex returns the mark with the given discrete index.
func (l LensSpec) MarkByIndex(index int) (Mark, bool) {
	for _, mark := range l.Marks {
		if mark.Index == index {
			return mark, true
		}
	}
	return Mark{}, false
}

// IsInfinite reports whether the distance denotes infinity.
func IsInfinite(distance float64) bool {
	return math.IsInf(distance, 1)
}
