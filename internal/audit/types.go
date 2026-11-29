package audit

const (
	VerdictLossless             = "lossless"
	VerdictMergeLossless        = "merge_lossless"
	VerdictLossRecoverable      = "loss_recoverable"
	VerdictLossIrreversible     = "loss_irreversible"
	VerdictSourceRebindOnly     = "source_rebind_only"
	VerdictRenderChangedOnly    = "render_changed_only"
	VerdictStructuralChangeOnly = "structural_change"
)

type Report struct {
	SchemaVersion             int          `json:"schema_version"`
	Shot                      Shot         `json:"shot"`
	Summary                   Summary      `json:"summary"`
	Transitions               []Transition `json:"transitions"`
	EarliestIrreversibleMerge *Transition  `json:"earliest_irreversible_merge,omitempty"`
	EarliestIrreversibleLoss  *Transition  `json:"earliest_irreversible_loss,omitempty"`
	Paths                     Paths        `json:"paths"`
	Warnings                  []string     `json:"warnings,omitempty"`
}

type Summary struct {
	StageCount              int    `json:"stage_count"`
	TransitionCount         int    `json:"transition_count"`
	MergeCount              int    `json:"merge_count"`
	LossEventCount          int    `json:"loss_event_count"`
	Irreversible            bool   `json:"irreversible"`
	SilentLoss              bool   `json:"silent_loss"`
	LostMasks               int    `json:"lost_masks"`
	LostStabilizers         int    `json:"lost_stabilizers"`
	LostEffects             int    `json:"lost_effects"`
	LostSourceBindings      int    `json:"lost_source_bindings"`
	UnrecoverableParameters int    `json:"unrecoverable_parameters"`
	Headline                string `json:"headline"`
}

type Transition struct {
	Index      int            `json:"index"`
	FromStage  string         `json:"from_stage"`
	ToStage    string         `json:"to_stage"`
	Operation  string         `json:"operation,omitempty"`
	At         string         `json:"at,omitempty"`
	LayerStack LayerStackDiff `json:"layer_stack"`
	Sources    SourceDiff     `json:"sources"`
	Render     RenderDiff     `json:"render"`
	Lost       LostRecords    `json:"lost"`
	Merge      MergeInfo      `json:"merge"`
	Verdict    string         `json:"verdict"`
	SilentLoss bool           `json:"silent_loss"`
}

type LayerStackDiff struct {
	Before        int                 `json:"before"`
	After         int                 `json:"after"`
	Removed       []LayerSummary      `json:"removed,omitempty"`
	Added         []LayerSummary      `json:"added,omitempty"`
	Changed       []LayerChange       `json:"changed,omitempty"`
	FlattenedFrom map[string][]string `json:"flattened_from,omitempty"`
	ExplicitMerge bool                `json:"explicit_merge"`
	CountReduced  bool                `json:"count_reduced"`
}

type LayerSummary struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	Kind          string `json:"kind,omitempty"`
	Source        string `json:"source,omitempty"`
	Masks         int    `json:"masks"`
	Effects       int    `json:"effects"`
	HasStabilizer bool   `json:"has_stabilizer"`
}

type LayerChange struct {
	ID     string   `json:"id"`
	Fields []string `json:"fields"`
	Before string   `json:"before_source,omitempty"`
	After  string   `json:"after_source,omitempty"`
}

type SourceDiff struct {
	Before           []string        `json:"before"`
	After            []string        `json:"after"`
	Removed          []string        `json:"removed,omitempty"`
	Added            []string        `json:"added,omitempty"`
	NewIntermediates []SourceSummary `json:"new_intermediates,omitempty"`
	Missing          []string        `json:"missing,omitempty"`
}

type SourceSummary struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Path        string   `json:"path,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
	DerivedFrom []string `json:"derived_from,omitempty"`
}

type RenderDiff struct {
	BeforeSHA       string   `json:"before_sha256,omitempty"`
	AfterSHA        string   `json:"after_sha256,omitempty"`
	BeforeFrames    int      `json:"before_frame_hashes,omitempty"`
	AfterFrames     int      `json:"after_frame_hashes,omitempty"`
	Status          string   `json:"status"`
	Reason          string   `json:"reason,omitempty"`
	MAE             *float64 `json:"mae,omitempty"`
	ChangedFraction *float64 `json:"changed_fraction,omitempty"`
}

type LostRecords struct {
	Masks            []RecordRef    `json:"masks,omitempty"`
	Stabilizers      []RecordRef    `json:"stabilizers,omitempty"`
	Effects          []RecordRef    `json:"effects,omitempty"`
	SourceBindings   []RecordRef    `json:"source_bindings,omitempty"`
	Modified         []RecordChange `json:"modified,omitempty"`
	ParameterCount   int            `json:"parameter_count"`
	RecoverableCount int            `json:"recoverable_parameter_count"`
	Unrecoverable    int            `json:"unrecoverable_parameter_count"`
}

type RecordRef struct {
	Kind        string `json:"kind"`
	Layer       string `json:"layer"`
	ID          string `json:"id"`
	Digest      string `json:"digest,omitempty"`
	Detail      string `json:"detail,omitempty"`
	Recoverable bool   `json:"recoverable"`
	RecoveredBy string `json:"recovered_by,omitempty"`
}

type RecordChange struct {
	Kind         string `json:"kind"`
	Layer        string `json:"layer"`
	ID           string `json:"id"`
	BeforeDigest string `json:"before_digest"`
	AfterDigest  string `json:"after_digest"`
}

type MergeInfo struct {
	Detected        bool     `json:"detected"`
	Explicit        bool     `json:"explicit"`
	CountReduced    bool     `json:"count_reduced"`
	FlattenedLayers []string `json:"flattened_layers,omitempty"`
}

type Paths struct {
	Preserve PathPlan `json:"preserve"`
	Redo     PathPlan `json:"redo"`
}

type PathPlan struct {
	Available bool       `json:"available"`
	Complete  bool       `json:"complete"`
	Basis     []string   `json:"basis,omitempty"`
	Steps     []PathStep `json:"steps,omitempty"`
	Limits    []string   `json:"limits,omitempty"`
}

type PathStep struct {
	Action string `json:"action"`
	Target string `json:"target,omitempty"`
	Detail string `json:"detail,omitempty"`
}
