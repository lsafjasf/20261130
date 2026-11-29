package fan

import "time"

// Options controls analysis. Zero values select the documented defaults.
type Options struct {
	FrameSize   int
	HopSize     int
	MinFanHz    float64
	MaxFanHz    float64
	SpeechGuard time.Duration
	VADMarginDB float64
	FanBlades   int
	MaxSegment  time.Duration
}

func (o Options) withDefaults(sampleRate int) Options {
	if o.FrameSize <= 0 {
		o.FrameSize = 2048
		if sampleRate >= 96000 {
			o.FrameSize = 4096
		}
		if o.FrameSize > 8192 {
			o.FrameSize = 8192
		}
	}
	if o.HopSize <= 0 {
		o.HopSize = o.FrameSize / 4
	}
	if o.MinFanHz <= 0 {
		o.MinFanHz = 40
	}
	if o.MaxFanHz <= 0 {
		o.MaxFanHz = 500
	}
	if o.SpeechGuard <= 0 {
		o.SpeechGuard = 120 * time.Millisecond
	}
	if o.VADMarginDB <= 0 {
		o.VADMarginDB = 7
	}
	if o.MaxSegment <= 0 {
		o.MaxSegment = 4 * time.Second
	}
	return o
}

// Span is a half-open time interval in seconds. Samples are also included so
// callers can edit audio without accumulating floating-point rounding error.
type Span struct {
	StartS      float64 `json:"start_s"`
	EndS        float64 `json:"end_s"`
	StartSample int     `json:"start_sample"`
	EndSample   int     `json:"end_sample"`
}

// SpeechSpan records the detected sentence boundaries and the guard interval
// that a denoiser should leave intact at both ends.
type SpeechSpan struct {
	Span
	PaddedStartS float64 `json:"padded_start_s"`
	PaddedEndS   float64 `json:"padded_end_s"`
	Confidence   float64 `json:"confidence"`
}

// FanEvent describes a time region where a stable harmonic fan signature was
// observed. FundamentalHz is the blade-pass (or lowest strong) harmonic.
type FanEvent struct {
	Span
	FundamentalHz float64   `json:"fundamental_hz"`
	HarmonicsHz   []float64 `json:"harmonics_hz"`
	Confidence    float64   `json:"confidence"`
	NoiseFloorDB  float64   `json:"noise_floor_db"`
}

// Recommendation is one edit decision for a contiguous audio interval.
type Recommendation struct {
	Span
	Action             string    `json:"action"`
	Reason             string    `json:"reason"`
	Confidence         float64   `json:"confidence"`
	FundamentalHz      float64   `json:"fundamental_hz,omitempty"`
	HarmonicsHz        []float64 `json:"harmonics_hz,omitempty"`
	NotchDepthDB       float64   `json:"notch_depth_db,omitempty"`
	NotchQ             float64   `json:"notch_q,omitempty"`
	NoiseFloorDB       float64   `json:"noise_floor_db"`
	AGCCompensationDB  float64   `json:"agc_compensation_db,omitempty"`
	PreserveEdges      bool      `json:"preserve_sentence_edges"`
	EdgeGuardMS        int       `json:"edge_guard_ms,omitempty"`
	SpeechOverlapRatio float64   `json:"speech_overlap_ratio"`
}

type FanSummary struct {
	Detected          bool      `json:"detected"`
	FundamentalHz     float64   `json:"fundamental_hz,omitempty"`
	BladePassPeriodMS float64   `json:"blade_pass_period_ms,omitempty"`
	Blades            int       `json:"blades,omitempty"`
	RPMPeriodS        float64   `json:"rpm_modulation_period_s,omitempty"`
	RPMPeriodConf     float64   `json:"rpm_period_confidence,omitempty"`
	EstimatedRPM      []float64 `json:"estimated_rpm,omitempty"`
	StableSpeed       bool      `json:"stable_speed"`
}

type AGCInfo struct {
	LikeRamp          bool    `json:"agc_like_ramp"`
	NoiseFloorMinDB   float64 `json:"noise_floor_min_db"`
	NoiseFloorMaxDB   float64 `json:"noise_floor_max_db"`
	NoiseFloorRangeDB float64 `json:"noise_floor_range_db"`
}

// Report is the stable machine-readable result emitted by the CLI.
type Report struct {
	Input       string           `json:"input"`
	SampleRate  int              `json:"sample_rate"`
	DurationS   float64          `json:"duration_s"`
	FrameMS     float64          `json:"frame_ms"`
	HopMS       float64          `json:"hop_ms"`
	Fan         FanSummary       `json:"fan"`
	AGC         AGCInfo          `json:"agc"`
	Sentences   []SpeechSpan     `json:"sentences"`
	FanEvents   []FanEvent       `json:"fan_events"`
	Suggestions []Recommendation `json:"suggestions"`
	Warnings    []string         `json:"warnings,omitempty"`
}
