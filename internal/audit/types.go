// Package audit cross-references camera lens metadata with scene cuts and
// external follow-focus logs to find lens parameters that were carried over
// or mismatched after a lens swap. It never talks to a camera SDK; all
// inputs are plain JSON files on a shared timeline (seconds).
package audit

// Sample is one lens-metadata record emitted by the camera.
type Sample struct {
	Time           float64 `json:"time"`            // seconds on the shared timeline
	FocalLengthMM  float64 `json:"focal_length_mm"` // reported focal length
	FocusDistanceM float64 `json:"focus_distance_m"`
	MotorPosition  int     `json:"motor_position"` // focus motor encoder value
}

// Cut is a picture cut point (edit decision / scene change).
type Cut struct {
	Time  float64 `json:"time"`
	Label string  `json:"label,omitempty"`
}

// FollowFocusEntry is one record from the external follow-focus unit log.
type FollowFocusEntry struct {
	Time           float64 `json:"time"`
	FocusDistanceM float64 `json:"focus_distance_m"`
	Source         string  `json:"source,omitempty"`
}

// Config tunes the detection tolerances.
type Config struct {
	FocusRelTol   float64 // relative tolerance when comparing focus distances
	FocalAbsTolMM float64 // absolute tolerance when comparing focal lengths
	AlignWindowS  float64 // max |dt| to pair a follow-focus entry with a sample
	CutWindowS    float64 // a change within this window of a cut counts as "at the cut"
	MinPairs      int     // min paired points before a systematic-offset verdict
}

// DefaultConfig returns reasonable starting tolerances.
func DefaultConfig() Config {
	return Config{
		FocusRelTol:   0.05,
		FocalAbsTolMM: 0.5,
		AlignWindowS:  0.5,
		CutWindowS:    1.0,
		MinPairs:      3,
	}
}

// Verdict classifies a finding.
type Verdict string

const (
	CarriedOver Verdict = "carried_over" // stale value kept after a lens swap
	Mismatched  Verdict = "mismatched"   // live value contradicts external evidence
	NeedsReview Verdict = "needs_review" // suspicious, but cannot be proven
)

// Parameter names used in findings.
const (
	ParamFocalLength   = "focal_length_mm"
	ParamFocusDistance = "focus_distance_m"
	ParamMotorPosition = "motor_position"
)

// Finding is one flagged parameter on a time range.
type Finding struct {
	Parameter string   `json:"parameter"`
	Verdict   Verdict  `json:"verdict"`
	Start     float64  `json:"start"`
	End       float64  `json:"end"`
	Detail    string   `json:"detail"`
	Evidence  []string `json:"evidence,omitempty"`
}

// Segment is the metadata timeline between two consecutive cuts.
type Segment struct {
	Index   int      `json:"index"`
	Start   float64  `json:"start"`
	End     float64  `json:"end"` // -1 for the open-ended tail
	Samples []Sample `json:"-"`
}

// Report is the full audit result.
type Report struct {
	Segments []Segment       `json:"segments"`
	Findings []Finding       `json:"findings"`
	Summary  map[Verdict]int `json:"summary"`
}
