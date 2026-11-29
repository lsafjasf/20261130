package pull

// Manifest is the root input document. Timeline frame numbers are absolute and
// inclusive at both ends. Source frame numbers are also absolute.
type Manifest struct {
	TimelineFPS float64 `json:"timeline_fps"`
	Shots       []Shot  `json:"shots"`
}

type Shot struct {
	ID         string       `json:"id"`
	Source     Source       `json:"source"`
	Timeline   Timeline     `json:"timeline"`
	SpeedCurve []SpeedPoint `json:"speed_curve,omitempty"`
	MustKeep   []MustKeep   `json:"must_keep,omitempty"`
}

type Source struct {
	File       string  `json:"file"`
	FPS        float64 `json:"fps"`
	StartFrame int64   `json:"start_frame"`
	FrameCount int64   `json:"frame_count,omitempty"`
}

type Timeline struct {
	StartFrame int64 `json:"start_frame"`
	EndFrame   int64 `json:"end_frame"`
}

// SpeedPoint defines a playback speed at a timeline frame. Speed 0.5 means
// half real time (slow motion), speed 2 means twice real time (fast motion).
// Frames may be fractional so curves can be authored at subframe precision.
type SpeedPoint struct {
	Frame float64 `json:"frame"`
	Speed float64 `json:"speed"`
}

type MustKeep struct {
	SourceFrame       *int64   `json:"source_frame,omitempty"`
	SourceFrameOffset *int64   `json:"source_frame_offset,omitempty"`
	SourceSeconds     *float64 `json:"source_seconds,omitempty"`
	Label             string   `json:"label,omitempty"`
}

type Report struct {
	SchemaVersion int          `json:"schema_version"`
	TimelineFPS   float64      `json:"timeline_fps"`
	Shots         []ShotReport `json:"shots"`
	Warnings      []Warning    `json:"warnings,omitempty"`
}

type ShotReport struct {
	ShotID             string       `json:"shot_id"`
	TimelineFPS        float64      `json:"timeline_fps"`
	SourceFile         string       `json:"source_file"`
	SourceFPS          float64      `json:"source_fps"`
	SourceStartFrame   int64        `json:"source_start_frame"`
	SourceFrameCount   int64        `json:"source_frame_count,omitempty"`
	TimelineStartFrame int64        `json:"timeline_start_frame"`
	TimelineEndFrame   int64        `json:"timeline_end_frame"`
	SpeedCurve         []SpeedPoint `json:"speed_curve"`
	Summary            ShotSummary  `json:"summary"`
	Frames             []FrameRow   `json:"frames"`
	MustKeep           []KeyReport  `json:"must_keep,omitempty"`
	PullFrames         []PullFrame  `json:"pull_frames"`
	Warnings           []Warning    `json:"warnings,omitempty"`
}

type ShotSummary struct {
	TimelineFrames        int `json:"timeline_frames"`
	EquivalentMappings    int `json:"equivalent_mappings"`
	NonEquivalentMappings int `json:"non_equivalent_mappings"`
	SourceFramesToPull    int `json:"source_frames_to_pull"`
	MustKeepFrames        int `json:"must_keep_frames"`
	MustKeepEquivalent    int `json:"must_keep_equivalent"`
	MustKeepNonEquivalent int `json:"must_keep_non_equivalent"`
	MustKeepExactBoundary int `json:"must_keep_exact_boundary"`
	MustKeepSampledMid    int `json:"must_keep_sampled_mid_frame"`
}

type FrameRow struct {
	TimelineFrame    int64        `json:"timeline_frame"`
	TimelineTimecode string       `json:"timeline_timecode"`
	TimelineSeconds  float64      `json:"timeline_seconds"`
	SourcePosition   float64      `json:"source_position"`
	SourceFrame      int64        `json:"source_frame"`
	SourceTimecode   string       `json:"source_timecode"`
	SourcePhase      float64      `json:"source_phase"`
	PlaybackSpeed    float64      `json:"playback_speed"`
	SourceWindow     SourceWindow `json:"source_window"`
	Mapping          string       `json:"mapping"`
	Equivalent       bool         `json:"equivalent"`
	Reasons          []string     `json:"reasons,omitempty"`
	MustKeepFrames   []int64      `json:"must_keep_frames,omitempty"`
}

// SourceWindow is [StartInclusive, EndInclusive]. It contains every source
// frame visible at any instant in the timeline frame's one-frame interval.
type SourceWindow struct {
	StartInclusive int64 `json:"start_inclusive"`
	EndInclusive   int64 `json:"end_inclusive"`
	FrameCount     int   `json:"frame_count"`
}

type KeyReport struct {
	SourceFrame             int64   `json:"source_frame"`
	SourceTimecode          string  `json:"source_timecode"`
	Label                   string  `json:"label,omitempty"`
	TimelinePosition        float64 `json:"timeline_position"`
	NearestTimelineFrame    int64   `json:"nearest_timeline_frame"`
	NearestTimelineTimecode string  `json:"nearest_timeline_timecode"`
	NearestSourceFrame      int64   `json:"nearest_source_frame"`
	DeltaTimelineFrames     float64 `json:"delta_timeline_frames"`
	NearestSourcePosition   float64 `json:"nearest_source_position"`
	DeltaSourceFrames       float64 `json:"delta_source_frames"`
	PlaybackSpeed           float64 `json:"playback_speed"`
	Equivalent              bool    `json:"equivalent"`
	Selected                bool    `json:"selected_by_timeline"`
	ExactBoundary           bool    `json:"exact_boundary"`
	SelectionStatus         string  `json:"selection_status"`
	Reason                  string  `json:"reason"`
}

type PullFrame struct {
	SourceFrame          int64   `json:"source_frame"`
	SourceTimecode       string  `json:"source_timecode"`
	TimelinePosition     float64 `json:"timeline_position"`
	NearestTimelineFrame int64   `json:"nearest_timeline_frame"`
	TimelineDeltaFrames  float64 `json:"timeline_delta_frames"`
	PlaybackSpeed        float64 `json:"playback_speed"`
	MustKeep             bool    `json:"must_keep"`
	Label                string  `json:"label,omitempty"`
	Equivalent           bool    `json:"equivalent"`
	ExactBoundary        bool    `json:"exact_boundary"`
	Mapping              string  `json:"mapping"`
}

type Warning struct {
	Code    string `json:"code"`
	ShotID  string `json:"shot_id,omitempty"`
	Message string `json:"message"`
}
