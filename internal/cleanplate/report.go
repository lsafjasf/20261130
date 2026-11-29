package cleanplate

// Reason is a stable machine-readable reason for rejecting a plate or
// requiring a shot to be re-delivered.
type Reason string

const (
	ReasonShotIDMismatch       Reason = "shot_id_mismatch"
	ReasonMissingShotID        Reason = "missing_shot_id"
	ReasonFrameIDsUnavailable  Reason = "frame_ids_unavailable"
	ReasonHeadFrameMismatch    Reason = "head_frame_mismatch"
	ReasonTailFrameMismatch    Reason = "tail_frame_mismatch"
	ReasonBurnedIn             Reason = "burned_in_version"
	ReasonNotTextless          Reason = "not_textless"
	ReasonBurnedOverlay        Reason = "burned_overlay_present"
	ReasonRetouchedSource      Reason = "retouched_source"
	ReasonBurnedSource         Reason = "burned_source"
	ReasonUnknownProvenance    Reason = "unknown_provenance"
	ReasonMissingHeadFrame     Reason = "missing_head_frame"
	ReasonMissingTailFrame     Reason = "missing_tail_frame"
	ReasonReferenceUnavailable Reason = "reference_frames_unavailable"
	ReasonReferenceUnreadable  Reason = "reference_frame_unreadable"
	ReasonCandidateUnreadable  Reason = "candidate_frame_unreadable"
	ReasonDimensionMismatch    Reason = "dimension_mismatch"
	ReasonHeadPictureMismatch  Reason = "head_picture_mismatch"
	ReasonTailPictureMismatch  Reason = "tail_picture_mismatch"
	ReasonDuplicateOfBurned    Reason = "duplicate_of_burned_source"
	ReasonMissingTextless      Reason = "missing_textless"
	ReasonOnlyBurnedSources    Reason = "only_burned_sources"
	ReasonNoAcceptableTextless Reason = "no_acceptable_textless"
)

// Status is the final per-shot result.
type Status string

const (
	StatusReady  Status = "textless_ok"
	StatusRemake Status = "remake_required"
)

// Config controls picture comparison.
type Config struct {
	// PixelThreshold is the per-channel absolute difference (0-255) at which
	// a pixel is counted as changed.
	PixelThreshold uint8
	// MaxMAE is the largest acceptable mean absolute RGB error, normalized
	// to 0..1.
	MaxMAE float64
	// MaxChangedFraction is the largest acceptable fraction of changed pixels.
	MaxChangedFraction float64
}

// DefaultConfig is deliberately conservative. Burned subtitles and logos
// normally affect only a small part of a frame; a different take does not.
func DefaultConfig() Config {
	return Config{
		PixelThreshold:     24,
		MaxMAE:             0.06,
		MaxChangedFraction: 0.20,
	}
}

// RegionCheck reports pixel differences inside one declared overlay region.
type RegionCheck struct {
	Name            string  `json:"name"`
	X               int     `json:"x"`
	Y               int     `json:"y"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	MAE             float64 `json:"mae"`
	ChangedFraction float64 `json:"changed_fraction"`
}

// FrameCheck is the result of comparing one candidate frame to one reference
// frame. Exact means every RGB channel matched byte for byte.
type FrameCheck struct {
	Position        string        `json:"position"`
	Reference       string        `json:"reference"`
	Candidate       string        `json:"candidate"`
	Width           int           `json:"width"`
	Height          int           `json:"height"`
	MAE             float64       `json:"mae"`
	ChangedFraction float64       `json:"changed_fraction"`
	Exact           bool          `json:"exact"`
	Mismatch        bool          `json:"mismatch"`
	Regions         []RegionCheck `json:"regions,omitempty"`
	Error           string        `json:"error,omitempty"`
}

// Rejection explains why one delivery is not an acceptable clean plate.
type Rejection struct {
	Delivery string       `json:"delivery"`
	Reasons  []Reason     `json:"reasons"`
	Checks   []FrameCheck `json:"checks,omitempty"`
}

// ShotResult is the audit result for one conformed shot.
type ShotResult struct {
	ID        string      `json:"id"`
	ConformID string      `json:"conform_id"`
	Status    Status      `json:"status"`
	Reasons   []Reason    `json:"reasons,omitempty"`
	Accepted  []string    `json:"accepted,omitempty"`
	Rejected  []Rejection `json:"rejected,omitempty"`
}

// Report is the complete audit.
type Report struct {
	FrameRate string       `json:"frame_rate,omitempty"`
	Shots     []ShotResult `json:"shots"`
	RemakeIDs []string     `json:"remake_ids"`
	Summary   Summary      `json:"summary"`
}

// Summary contains the counts needed by CI and producers.
type Summary struct {
	Shots      int `json:"shots"`
	Ready      int `json:"ready"`
	MustRemake int `json:"must_remake"`
}
