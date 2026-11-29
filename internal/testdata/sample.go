package testdata

import (
	"math"

	"focusaudit/internal/focusio"
)

func inf() float64 { return math.Inf(1) }

// SampleLensSpec mirrors examples/lens.csv for in-memory tests.
func SampleLensSpec() focusio.LensSpec {
	return focusio.LensSpec{
		Name:               "sample-lens",
		DefaultToleranceMM: 0.3,
		Marks: []focusio.Mark{
			{Index: 0, DistanceM: 1.0, Label: "1m", ExpectedFocalMM: 35.0, FocalToleranceMM: 0.3},
			{Index: 1, DistanceM: 1.5, Label: "1.5m", ExpectedFocalMM: 34.6, FocalToleranceMM: 0.3},
			{Index: 2, DistanceM: 2.5, Label: "2.5m", ExpectedFocalMM: 34.3, FocalToleranceMM: 0.3},
			{Index: 3, DistanceM: 3.0, Label: "3m", ExpectedFocalMM: 34.1, FocalToleranceMM: 0.3},
			{Index: 4, DistanceM: 5.0, Label: "5m", ExpectedFocalMM: 33.9, FocalToleranceMM: 0.3},
			{Index: 5, DistanceM: inf(), Label: "infinity", ExpectedFocalMM: 33.7, FocalToleranceMM: 0.3},
		},
	}
}

// Frame builds a frame row at 25 fps for the given number and focus mark.
func Frame(number, mark int) focusio.Frame {
	spec := SampleLensSpec()
	frame := focusio.Frame{
		Number:      number,
		TimeSeconds: float64(number) / 25.0,
		FocusMark:   mark,
	}
	if mark >= 0 {
		if calibrated, ok := spec.MarkByIndex(mark); ok {
			frame.FocalLengthMM = calibrated.ExpectedFocalMM
			frame.HasFocalLength = true
		}
	}
	return frame
}

// Pull builds a pull event with an explicit from distance.
func Pull(id string, timeSeconds, from, to float64) focusio.PullEvent {
	return focusio.PullEvent{
		ID:           id,
		TimeSeconds:  timeSeconds,
		FromDistance: from,
		ToDistance:   to,
		HasFrom:      true,
	}
}
