package report

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"

	"focusaudit/internal/align"
	"focusaudit/internal/detect"
	"focusaudit/internal/focusio"
)

// Output is the machine-readable audit report.
type Output struct {
	Metadata      Metadata         `json:"metadata"`
	Summary       Summary          `json:"summary"`
	AlignedPulls  []AlignedPull    `json:"aligned_pulls"`
	UnmappedPulls []UnmappedPull   `json:"unmapped_pulls"`
	Findings      []detect.Finding `json:"findings"`
}

// Metadata captures the run configuration and input coverage.
type Metadata struct {
	LensName        string  `json:"lens_name"`
	FrameCount      int     `json:"frame_count"`
	FirstFrameTimeS float64 `json:"first_frame_time_s"`
	LastFrameTimeS  float64 `json:"last_frame_time_s"`
	MaxGapSeconds   float64 `json:"max_gap_seconds"`
	MaxLagFrames    int     `json:"max_lag_frames"`
}

// Summary gives headline counts for quick triage.
type Summary struct {
	TotalPulls             int            `json:"total_pulls"`
	AlignedPulls           int            `json:"aligned_pulls"`
	UnmappedPulls          int            `json:"unmapped_pulls"`
	FindingsBySeverity     map[string]int `json:"findings_by_severity"`
	FindingsByType         map[string]int `json:"findings_by_type"`
	InvalidFocusMarkFrames []int          `json:"invalid_focus_mark_frames"`
}

// AlignedPull is one pull that was anchored to a frame.
type AlignedPull struct {
	PullID           string    `json:"pull_id"`
	EventTimeS       float64   `json:"event_time_s"`
	FromDistanceM    *Distance `json:"from_distance_m"`
	ToDistanceM      Distance  `json:"to_distance_m"`
	AnchorFrame      *int      `json:"anchor_frame"`
	AnchorGapSeconds float64   `json:"anchor_gap_seconds"`
	WindowFrames     []int     `json:"window_frames"`
	ExpectedMark     int       `json:"expected_mark"`
	ObservedMark     int       `json:"observed_mark"`
	ReachedTarget    bool      `json:"reached_target"`
	LagFrames        int       `json:"lag_frames"`
	LagSeconds       float64   `json:"lag_seconds"`
	QuantizationM    float64   `json:"quantization_residual_m"`
}

// UnmappedPull preserves every pull that could not be placed on a frame.
type UnmappedPull struct {
	PullID        string    `json:"pull_id"`
	EventTimeS    float64   `json:"event_time_s"`
	FromDistanceM *Distance `json:"from_distance_m"`
	ToDistanceM   Distance  `json:"to_distance_m"`
	Reason        string    `json:"reason"`
}

// Build assembles the report from alignment and detection results.
func Build(lensName string, frames []focusio.Frame, alignment align.Result, detection detect.Report, maxGapSeconds float64, maxLagFrames int) Output {
	output := Output{
		Metadata: Metadata{
			LensName:        lensName,
			FrameCount:      len(frames),
			FirstFrameTimeS: alignment.FirstTime,
			LastFrameTimeS:  alignment.LastTime,
			MaxGapSeconds:   maxGapSeconds,
			MaxLagFrames:    maxLagFrames,
		},
		Summary: Summary{
			TotalPulls:             len(alignment.Pulls),
			FindingsBySeverity:     map[string]int{},
			FindingsByType:         map[string]int{},
			InvalidFocusMarkFrames: []int{},
		},
		Findings: append([]detect.Finding(nil), detection.Findings...),
	}
	sort.Ints(output.Summary.InvalidFocusMarkFrames)
	output.Summary.InvalidFocusMarkFrames = append(output.Summary.InvalidFocusMarkFrames, detection.InvalidFrames...)
	sort.Ints(output.Summary.InvalidFocusMarkFrames)

	diagnosticByPull := map[string]detect.PullDiagnostics{}
	for _, diagnostic := range detection.Diagnostics {
		diagnosticByPull[diagnostic.PullID] = diagnostic
	}

	for _, pull := range alignment.Pulls {
		if !pull.Mapped {
			output.Summary.UnmappedPulls++
			output.UnmappedPulls = append(output.UnmappedPulls, UnmappedPull{
				PullID:        pull.Pull.ID,
				EventTimeS:    pull.Pull.TimeSeconds,
				FromDistanceM: optionalDistance(pull.Pull),
				ToDistanceM:   Distance{Value: pull.Pull.ToDistance, Set: true},
				Reason:        pull.UnmappedReason,
			})
			continue
		}
		output.Summary.AlignedPulls++
		diagnostic := diagnosticByPull[pull.Pull.ID]
		entry := AlignedPull{
			PullID:           pull.Pull.ID,
			EventTimeS:       pull.Pull.TimeSeconds,
			FromDistanceM:    optionalDistance(pull.Pull),
			ToDistanceM:      Distance{Value: pull.Pull.ToDistance, Set: true},
			AnchorFrame:      diagnostic.AnchorFrame,
			AnchorGapSeconds: diagnostic.AnchorGapSeconds,
			WindowFrames:     windowFrameNumbers(frames, pull.Window),
			ExpectedMark:     diagnostic.ExpectedMark,
			ObservedMark:     diagnostic.ObservedMark,
			ReachedTarget:    diagnostic.ReachedTarget,
			LagFrames:        diagnostic.LagFrames,
			LagSeconds:       diagnostic.LagSeconds,
			QuantizationM:    diagnostic.QuantizationM,
		}
		output.AlignedPulls = append(output.AlignedPulls, entry)
	}

	for _, finding := range output.Findings {
		output.Summary.FindingsBySeverity[finding.Severity]++
		output.Summary.FindingsByType[finding.Type]++
	}
	return output
}

func optionalDistance(pull focusio.PullEvent) *Distance {
	if !pull.HasFrom {
		return nil
	}
	return &Distance{Value: pull.FromDistance, Set: true}
}

func windowFrameNumbers(frames []focusio.Frame, window align.Window) []int {
	if window.StartIndex >= window.EndIndex || window.StartIndex >= len(frames) {
		return []int{}
	}
	end := window.EndIndex
	if end >= len(frames) {
		end = len(frames)
	}
	if end <= window.StartIndex {
		return []int{}
	}
	numbers := make([]int, 0, end-window.StartIndex)
	for _, frame := range frames[window.StartIndex:end] {
		numbers = append(numbers, frame.Number)
	}
	return numbers
}

// WriteJSON emits the full report as indented JSON. Infinite distances are
// encoded as the string "Infinity" via a custom marshaller.
func WriteJSON(output Output, writer io.Writer) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(output); err != nil {
		return err
	}
	return nil
}

// DistanceText renders a distance for human output.
func DistanceText(distance float64) string {
	if math.IsInf(distance, 1) {
		return "inf"
	}
	if math.IsInf(distance, -1) {
		return "-inf"
	}
	return fmt.Sprintf("%.3fm", distance)
}

// WriteText emits a short operator-friendly summary.
func WriteText(output Output, writer io.Writer) {
	fmt.Fprintf(writer, "Lens: %s | frames: %d (%.3fs..%.3fs)\n", output.Metadata.LensName, output.Metadata.FrameCount, output.Metadata.FirstFrameTimeS, output.Metadata.LastFrameTimeS)
	fmt.Fprintf(writer, "Pulls: %d total, %d aligned, %d unmapped\n", output.Summary.TotalPulls, output.Summary.AlignedPulls, output.Summary.UnmappedPulls)
	for _, pull := range output.AlignedPulls {
		frameText := "-"
		if pull.AnchorFrame != nil {
			frameText = fmt.Sprintf("%d", *pull.AnchorFrame)
		}
		fmt.Fprintf(writer, "  [%s] t=%.3fs target=%s anchor=frame%s gap=%.3fs mark %d->%d reached=%t lag=%df/%.3fs quant=%.3fm\n",
			pull.PullID, pull.EventTimeS, DistanceText(pull.ToDistanceM.Value), frameText, pull.AnchorGapSeconds,
			pull.ExpectedMark, pull.ObservedMark, pull.ReachedTarget, pull.LagFrames, pull.LagSeconds, pull.QuantizationM)
	}
	for _, pull := range output.UnmappedPulls {
		fmt.Fprintf(writer, "  [%s] t=%.3fs target=%s UNMAPPED reason=%s\n", pull.PullID, pull.EventTimeS, DistanceText(pull.ToDistanceM.Value), pull.Reason)
	}
	if len(output.Findings) == 0 {
		fmt.Fprintln(writer, "Findings: none")
		return
	}
	fmt.Fprintf(writer, "Findings: %d\n", len(output.Findings))
	for _, finding := range output.Findings {
		fmt.Fprintf(writer, "  %s %s: %s\n", finding.Severity, finding.Type, finding.Message)
	}
}
