package detect

import (
	"fmt"
	"math"

	"focusaudit/internal/align"
	"focusaudit/internal/focusio"
	"focusaudit/internal/lens"
)

func framesInWindow(frames []focusio.Frame, window align.Window) []focusio.Frame {
	if window.StartIndex >= window.EndIndex || window.StartIndex >= len(frames) {
		return nil
	}
	end := window.EndIndex
	if end >= len(frames) {
		end = len(frames) - 1
	}
	if end <= window.StartIndex {
		return nil
	}
	return frames[window.StartIndex:end]
}

func firstSettledFrame(windowFrames []focusio.Frame, valid map[int]focusio.Frame, expectedMark int) *focusio.Frame {
	for index := range windowFrames {
		frame, ok := valid[windowFrames[index].Number]
		if !ok {
			continue
		}
		if frame.FocusMark == expectedMark {
			copyFrame := frame
			return &copyFrame
		}
	}
	return nil
}

func lastValidFrameInWindow(windowFrames []focusio.Frame, valid map[int]focusio.Frame) *focusio.Frame {
	for index := len(windowFrames) - 1; index >= 0; index-- {
		if frame, ok := valid[windowFrames[index].Number]; ok {
			copyFrame := frame
			return &copyFrame
		}
	}
	return nil
}

func framesNumbers(windowFrames []focusio.Frame) []int {
	numbers := make([]int, 0, len(windowFrames))
	for _, frame := range windowFrames {
		numbers = append(numbers, frame.Number)
	}
	return numbers
}

// detectSkippedSteps scans every adjacent valid-frame transition across the
// whole clip. A step gap greater than one calibrated mark means the lens
// jumped over intermediate discrete positions.
func detectSkippedSteps(
	alignment align.Result,
	frames []focusio.Frame,
	valid map[int]focusio.Frame,
	spec focusio.LensSpec,
	report *Report,
) {
	var previous *focusio.Frame
	for _, frame := range frames {
		current, ok := valid[frame.Number]
		if !ok {
			continue
		}
		if previous != nil && current.FocusMark != previous.FocusMark {
			gap, err := lens.StepDistance(spec, previous.FocusMark, current.FocusMark)
			if err == nil && gap > 1 {
				report.Findings = append(report.Findings, Finding{
					Type:      TypeSkip,
					Severity:  "error",
					PullID:    alignment.FramePull[current.Number],
					Message:   fmt.Sprintf("focus jumped from mark %d to mark %d between frames %d and %d, skipping %d step(s)", previous.FocusMark, current.FocusMark, previous.Number, current.Number, gap-1),
					FramePair: []int{previous.Number, current.Number},
					FromMark:  previous.FocusMark,
					ToMark:    current.FocusMark,
					StepGap:   gap,
				})
			}
		}
		previous = &current
	}
}

// detectBreathing groups consecutive frames per focus mark and compares
// the measured focal length with the calibrated breathing-compensation
// value. The longest violating run per mark is reported once.
func detectBreathing(
	alignment align.Result,
	frames []focusio.Frame,
	valid map[int]focusio.Frame,
	spec focusio.LensSpec,
	report *Report,
) {
	type run struct {
		mark         int
		frames       []int
		maxDeviation float64
		tolerance    float64
		pullID       string
	}

	var runs []*run
	var current *run
	flush := func() {
		if current != nil {
			runs = append(runs, current)
			current = nil
		}
	}

	for _, frame := range frames {
		validFrame, ok := valid[frame.Number]
		if !ok || !validFrame.HasFocalLength {
			flush()
			continue
		}
		mark, ok := spec.MarkByIndex(validFrame.FocusMark)
		if !ok {
			flush()
			continue
		}
		deviation := math.Abs(validFrame.FocalLengthMM - mark.ExpectedFocalMM)
		if deviation <= mark.FocalToleranceMM {
			flush()
			continue
		}
		if current == nil || current.mark != mark.Index {
			flush()
			current = &run{
				mark:      mark.Index,
				tolerance: mark.FocalToleranceMM,
				pullID:    alignment.FramePull[frame.Number],
			}
		}
		current.frames = append(current.frames, frame.Number)
		if deviation > current.maxDeviation {
			current.maxDeviation = deviation
		}
	}
	flush()

	for _, violation := range runs {
		report.Findings = append(report.Findings, Finding{
			Type:           TypeBreathing,
			Severity:       "error",
			PullID:         violation.pullID,
			Message:        fmt.Sprintf("focal length deviates from calibrated breathing compensation at mark %d over frames %d..%d; max deviation %.3fmm exceeds tolerance %.3fmm", violation.mark, violation.frames[0], violation.frames[len(violation.frames)-1], violation.maxDeviation, violation.tolerance),
			Frames:         violation.frames,
			FocusMark:      violation.mark,
			MaxDeviationMM: violation.maxDeviation,
			ToleranceMM:    violation.tolerance,
		})
	}
}
