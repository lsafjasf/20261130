// Package safeframe audits field proxies for monitor overlays (safety-frame
// borders and center marks) that have been baked into the encoded pixels.
//
// A verdict is only reached by combining three independent evidence channels:
// temporal stability of candidate pixels across frames, pixel color matching
// the monitor overlay color specification, and recording metadata of proxy
// versus camera original.
//
// A line that genuinely exists in the photographed scene also looks stable and
// can match the overlay color, so every baked verdict additionally requires
// the geometry to be absent from the matched camera-original frames.
package safeframe

// Verdict is the per-clip conclusion.
type Verdict string

const (
	// VerdictBaked means the overlay was found encoded into proxy pixels and
	// is not present on the matched camera original.
	VerdictBaked Verdict = "overlay_baked"
	// VerdictClean means the proxy shows no baked monitor overlay.
	VerdictClean Verdict = "no_overlay"
	// VerdictReview means evidence is insufficient; a human must look.
	VerdictReview Verdict = "needs_review"
)

// Component names the overlay element under test.
type Component string

const (
	ComponentSafetyFrame Component = "safety_frame"
	ComponentCenterMark  Component = "center_mark"
)

// Reason is a stable, machine-readable explanation attached to a verdict.
type Reason string

const (
	ReasonStableColoredGeometry  Reason = "stable_colored_geometry"
	ReasonAbsentOnOriginal       Reason = "absent_on_camera_original"
	ReasonPresentOnOriginal      Reason = "present_on_camera_original"
	ReasonProxyMetadataDerived   Reason = "proxy_metadata_indicates_derived_encode"
	ReasonNoCandidatePixels      Reason = "no_stable_overlay_color_pixels"
	ReasonNoMotionDiversity      Reason = "insufficient_motion_diversity"
	ReasonOriginalUnavailable    Reason = "camera_original_unavailable"
	ReasonSampleCountMismatch    Reason = "frame_sample_count_mismatch"
	ReasonFrameDecodeFailed      Reason = "frame_decode_failed"
	ReasonNoGeometryAtCandidate  Reason = "candidate_pixels_form_no_recognized_geometry"
	ReasonIntermittentCandidates Reason = "overlay_candidates_only_in_some_samples"
	ReasonNoMetadata             Reason = "recording_metadata_unavailable"
	ReasonDimensionsDiffer       Reason = "proxy_original_dimensions_differ"
)

// RGB is an 8-bit reference color for the monitor overlay.
type RGB struct {
	R uint8 `json:"r"`
	G uint8 `json:"g"`
	B uint8 `json:"b"`
}

// ColorSpec describes an overlay color and its per-channel match tolerance.
type ColorSpec struct {
	Name      string `json:"name"`
	RGB       RGB    `json:"rgb"`
	Tolerance int    `json:"tolerance"`
}

// MediaRef groups a media file, its optional ffprobe JSON sidecar, and the
// still frames extracted from it for analysis.
type MediaRef struct {
	File         string   `json:"file,omitempty"`
	ProbeJSON    string   `json:"probe_json,omitempty"`
	FrameSamples []string `json:"frame_samples"`
}

// Clip pairs one field proxy with its camera original. Frame samples are
// matched by index: sample i of both sides must share a source timecode.
type Clip struct {
	ID            string     `json:"id"`
	Proxy         MediaRef   `json:"proxy"`
	Original      *MediaRef  `json:"original,omitempty"`
	ExpectedColor *ColorSpec `json:"expected_overlay_color,omitempty"`
}

// Manifest is the audit input.
type Manifest struct {
	FrameRate string `json:"frame_rate,omitempty"`
	Clips     []Clip `json:"clips"`
}

// Line is one detected straight segment in image coordinates.
type Line struct {
	Horizontal bool `json:"horizontal"`
	// Position is y for horizontal lines, x for vertical lines.
	Position int `json:"position"`
	Start    int `json:"start"`
	End      int `json:"end"`
}

// Geometry describes recognized overlay structure inside one frame.
type Geometry struct {
	HorizontalLines []Line `json:"horizontal_lines,omitempty"`
	VerticalLines   []Line `json:"vertical_lines,omitempty"`
	// SafetyFrame is true when a symmetric inset rectangle was assembled.
	SafetyFrame bool `json:"safety_frame"`
	// CenterMark is true when opposing short segments meet at frame center.
	CenterMark bool `json:"center_mark"`
}

// SampleEvidence is the per-sample geometry result for one side of a clip.
type SampleEvidence struct {
	Frame           string   `json:"frame"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	ColorMatchCount int      `json:"color_match_pixels"`
	Geometry        Geometry `json:"geometry"`
	Error           string   `json:"error,omitempty"`
}

// TemporalEvidence summarizes stability over the proxy sample sequence.
type TemporalEvidence struct {
	Samples            int     `json:"samples"`
	Decoded            int     `json:"decoded"`
	StableFraction     float64 `json:"stable_fraction"`
	MotionFraction     float64 `json:"motion_fraction"`
	MotionDiverse      bool    `json:"motion_diverse"`
	CandidateFraction  float64 `json:"candidate_fraction"`
	PersistentFraction float64 `json:"persistent_fraction"`
	StableFractionPass bool    `json:"stable_fraction_pass"`
	PersistentPass     bool    `json:"persistent_pass"`
}

// ComponentEvidence is the combined result for one overlay element.
type ComponentEvidence struct {
	Component       Component        `json:"component"`
	ProxySamples    []SampleEvidence `json:"proxy_samples"`
	OriginalSamples []SampleEvidence `json:"original_samples,omitempty"`
	Temporal        TemporalEvidence `json:"temporal"`
	// OverlapFraction compares proxy candidate pixels with the original at
	// matched coordinates (scaled to common dimensions).
	OverlapFraction float64  `json:"overlap_fraction,omitempty"`
	PresentProxy    bool     `json:"present_in_proxy"`
	PresentOriginal bool     `json:"present_in_original"`
	Reasons         []Reason `json:"reasons,omitempty"`
}

// MetadataEvidence records the proxy-vs-original container comparison. It is
// corroborating evidence only; pixels must prove the bake.
type MetadataEvidence struct {
	ProxyFile      string   `json:"proxy_file,omitempty"`
	OriginalFile   string   `json:"original_file,omitempty"`
	ProxyCodec     string   `json:"proxy_codec,omitempty"`
	OriginalCodec  string   `json:"original_codec,omitempty"`
	ProxyPixFmt    string   `json:"proxy_pixel_format,omitempty"`
	OriginalPixFmt string   `json:"original_pixel_format,omitempty"`
	ProxyColor     string   `json:"proxy_color_label,omitempty"`
	OriginalColor  string   `json:"original_color_label,omitempty"`
	ProxyWidth     int      `json:"proxy_width,omitempty"`
	ProxyHeight    int      `json:"proxy_height,omitempty"`
	OriginalWidth  int      `json:"original_width,omitempty"`
	OriginalHeight int      `json:"original_height,omitempty"`
	Signals        []Reason `json:"derived_encode_signals,omitempty"`
	Error          string   `json:"error,omitempty"`
}

// ClipResult is the full audit output for one clip.
type ClipResult struct {
	ID         string              `json:"id"`
	Verdict    Verdict             `json:"verdict"`
	Reasons    []Reason            `json:"reasons,omitempty"`
	Components []ComponentEvidence `json:"components"`
	Metadata   MetadataEvidence    `json:"metadata"`
}

// Report aggregates every clip.
type Report struct {
	FrameRate string       `json:"frame_rate,omitempty"`
	Clips     []ClipResult `json:"clips"`
	Affected  []string     `json:"affected_clip_ids"`
	Summary   Summary      `json:"summary"`
}

// Summary holds the counts used by CI gates.
type Summary struct {
	Clips       int `json:"clips"`
	Clean       int `json:"no_overlay"`
	Baked       int `json:"overlay_baked"`
	NeedsReview int `json:"needs_review"`
}
