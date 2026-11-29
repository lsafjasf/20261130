package detect

import (
	"fmt"
	"math"

	"focusaudit/internal/align"
	"focusaudit/internal/focusio"
	"focusaudit/internal/lens"
)

// Config holds the anomaly thresholds. Zero values select sensible defaults.
type Config struct {
	MaxLagFrames int
}

// Finding is one detected anomaly or metadata problem.
type Finding struct {
	Type           string  `json:"type"`
	Severity       string  `json:"severity"`
	PullID         string  `json:"pull_id,omitempty"`
	Message        string  `json:"message"`
	FramePair      []int   `json:"frame_pair,omitempty"`
	Frames         []int   `json:"frames,omitempty"`
	FromMark       int     `json:"from_mark,omitempty"`
	ToMark         int     `json:"to_mark,omitempty"`
	ExpectedMark   int     `json:"expected_mark,omitempty"`
	ObservedMark   int     `json:"observed_mark,omitempty"`
	StepGap        int     `json:"step_gap,omitempty"`
	MaxDeviationMM float64 `json:"max_deviation_mm,omitempty"`
	ToleranceMM    float64 `json:"tolerance_mm,omitempty"`
	FocusMark      int     `json:"focus_mark,omitempty"`
	FrameNumber    int     `json:"frame_number,omitempty"`
}

const (
	TypeLag            = "lag"
	TypeSkip           = "skipped_step"
	TypeBreathing      = "breathing_compensation_error"
	TypeTargetMismatch = "target_not_reached"
	TypeInvalidMark    = "invalid_focus_mark"
	TypeQuantization   = "quantization_residual"
)

// PullDiagnostics carries per-pull alignment and detection details.
type PullDiagnostics struct {
	PullID           string
	Mapped           bool
	UnmappedReason   string
	AnchorFrame      *int
	AnchorGapSeconds float64
	ExpectedMark     int
	ObservedMark     int
	ReachedTarget    bool
	LagFrames        int
	LagSeconds       float64
	QuantizationM    float64
}

// Report is the full detection result.
type Report struct {
	Findings      []Finding
	Diagnostics   []PullDiagnostics
	InvalidFrames []int
}

// Run performs all checks against the aligned inputs.
func Run(pulls []focusio.PullEvent, frames []focusio.Frame, spec focusio.LensSpec, alignment align.Result, config Config) (Report, error) {
	if err := lens.Validate(spec); err != nil {
		return Report{}, err
	}
	if config.MaxLagFrames <= 0 {
		config.MaxLagFrames = 2
	}

	frames = append([]focusio.Frame(nil), alignment.Frames...)

	report := Report{}
	expectedMarks := make(map[string]int, len(alignment.Pulls))
	for _, alignment := range alignment.Pulls {
		mark, err := lens.NearestMark(spec, alignment.Pull.ToDistance)
		if err != nil {
			return Report{}, err
		}
		expectedMarks[alignment.Pull.ID] = mark.Index
	}

	validFrames := reportInvalidMarks(frames, spec, &report)
	detectLags(alignment, frames, validFrames, spec, expectedMarks, config.MaxLagFrames, &report)
	detectSkippedSteps(alignment, frames, validFrames, spec, &report)
	detectBreathing(alignment, frames, validFrames, spec, &report)
	return report, nil
}

func reportInvalidMarks(frames []focusio.Frame, spec focusio.LensSpec, report *Report) map[int]focusio.Frame {
	valid := make(map[int]focusio.Frame, len(frames))
	for _, frame := range frames {
		if frame.FocusMark < 0 {
			continue
		}
		if _, ok := spec.MarkByIndex(frame.FocusMark); !ok {
			report.InvalidFrames = append(report.InvalidFrames, frame.Number)
			report.Findings = append(report.Findings, Finding{
				Type:         TypeInvalidMark,
				Severity:     "error",
				Message:      fmt.Sprintf("frame %d reports focus mark %d which is not in the lens calibration table", frame.Number, frame.FocusMark),
				FrameNumber:  frame.Number,
				ObservedMark: frame.FocusMark,
			})
			continue
		}
		valid[frame.Number] = frame
	}
	return valid
}

func detectLags(
	alignment align.Result,
	frames []focusio.Frame,
	valid map[int]focusio.Frame,
	spec focusio.LensSpec,
	expectedMarks map[string]int,
	maxLagFrames int,
	report *Report,
) {
	for _, pull := range alignment.Pulls {
		diagnostic := PullDiagnostics{
			PullID:         pull.Pull.ID,
			Mapped:         pull.Mapped,
			UnmappedReason: pull.UnmappedReason,
			ExpectedMark:   expectedMarks[pull.Pull.ID],
			ObservedMark:   -1,
		}
		if pull.AnchorFrame != nil {
			diagnostic.AnchorFrame = &pull.AnchorFrame.Number
			diagnostic.AnchorGapSeconds = pull.AnchorGapSeconds
		}
		if targetMark, ok := spec.MarkByIndex(expectedMarks[pull.Pull.ID]); ok && !focusio.IsInfinite(pull.Pull.ToDistance) {
			diagnostic.QuantizationM = math.Abs(pull.Pull.ToDistance - targetMark.DistanceM)
		}

		if !pull.Mapped || pull.Window.StartIndex > pull.Window.EndIndex {
			report.Diagnostics = append(report.Diagnostics, diagnostic)
			continue
		}

		windowFrames := framesInWindow(frames, pull.Window)
		settled := firstSettledFrame(windowFrames, valid, expectedMarks[pull.Pull.ID])
		lastValid := lastValidFrameInWindow(windowFrames, valid)
		if lastValid != nil {
			diagnostic.ObservedMark = lastValid.FocusMark
			diagnostic.ReachedTarget = lastValid.FocusMark == expectedMarks[pull.Pull.ID]
		}

		if pull.AnchorFrame != nil && settled != nil {
			diagnostic.LagFrames = settled.Number - pull.AnchorFrame.Number
			diagnostic.LagSeconds = settled.TimeSeconds - pull.AnchorFrame.TimeSeconds
			if diagnostic.LagFrames > maxLagFrames {
				report.Findings = append(report.Findings, Finding{
					Type:         TypeLag,
					Severity:     "warning",
					PullID:       pull.Pull.ID,
					Message:      fmt.Sprintf("pull %s took %d frames (%.3fs) to settle on mark %d, limit is %d frames", pull.Pull.ID, diagnostic.LagFrames, diagnostic.LagSeconds, expectedMarks[pull.Pull.ID], maxLagFrames),
					FramePair:    []int{pull.AnchorFrame.Number, settled.Number},
					ExpectedMark: expectedMarks[pull.Pull.ID],
				})
			}
		}
		if lastValid != nil && !diagnostic.ReachedTarget {
			report.Findings = append(report.Findings, Finding{
				Type:         TypeTargetMismatch,
				Severity:     "error",
				PullID:       pull.Pull.ID,
				Message:      fmt.Sprintf("pull %s never reached expected mark %d; last observed mark is %d", pull.Pull.ID, expectedMarks[pull.Pull.ID], lastValid.FocusMark),
				Frames:       framesNumbers(windowFrames),
				ExpectedMark: expectedMarks[pull.Pull.ID],
				ObservedMark: lastValid.FocusMark,
			})
		}
		report.Diagnostics = append(report.Diagnostics, diagnostic)
	}
}
