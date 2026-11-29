package conform

import "fmt"

// Status is the match state of one render.
type Status string

const (
	StatusUnique    Status = "unique"
	StatusAmbiguous Status = "ambiguous"
	StatusInvalid   Status = "invalid"
	StatusConflict  Status = "conflict"
)

// ActionKind is a planned filesystem operation.
type ActionKind string

const (
	ActionCopy ActionKind = "copy"
	ActionSkip ActionKind = "skip"
)

// Report is the deterministic result of analyzing a manifest.
type Report struct {
	Schema      string          `json:"schema"`
	OK          bool            `json:"ok"`
	Destination string          `json:"destination"`
	Summary     Summary         `json:"summary"`
	Renders     []RenderResult  `json:"renders"`
	Unmatched   []UnmatchedItem `json:"unmatched"`
	Conflicts   []Conflict      `json:"conflicts"`
	Actions     []Action        `json:"actions"`
	Apply       *ApplySummary   `json:"apply,omitempty"`
}

// Summary contains render-status and planned-action counts.
type Summary struct {
	Renders   int `json:"renders"`
	Unique    int `json:"unique"`
	Ambiguous int `json:"ambiguous"`
	Invalid   int `json:"invalid"`
	Conflicts int `json:"conflicts"`
	ToCopy    int `json:"to_copy"`
	ToSkip    int `json:"to_skip"`
}

// RenderResult records one render decision.
type RenderResult struct {
	Index        int    `json:"index"`
	Label        string `json:"label"`
	File         string `json:"file"`
	SourceMedia  string `json:"source_media,omitempty"`
	ShotName     string `json:"shot_name,omitempty"`
	Version      string `json:"version,omitempty"`
	StartFrame   int64  `json:"start_frame"`
	EndFrame     int64  `json:"end_frame"`
	SourceSHA256 string `json:"source_sha256,omitempty"`
	IdentityID   string `json:"identity_id,omitempty"`
	Destination  string `json:"destination,omitempty"`
	Status       Status `json:"status"`
	Reason       string `json:"reason,omitempty"`
}

// UnmatchedItem is a render that cannot be mapped one-to-one to an identity.
type UnmatchedItem struct {
	Index        int    `json:"index"`
	Label        string `json:"label"`
	File         string `json:"file"`
	ShotName     string `json:"shot_name,omitempty"`
	Version      string `json:"version,omitempty"`
	StartFrame   int64  `json:"start_frame"`
	EndFrame     int64  `json:"end_frame"`
	SourceSHA256 string `json:"source_sha256,omitempty"`
	IdentityID   string `json:"identity_id,omitempty"`
	Status       Status `json:"status"`
	Reason       string `json:"reason"`
}

// Conflict describes a reason the batch cannot be published safely.
type Conflict struct {
	Kind          string `json:"kind"`
	RenderIndexes []int  `json:"render_indexes"`
	Destination   string `json:"destination,omitempty"`
	Message       string `json:"message"`
}

// Action is a safe operation planned for a unique render.
type Action struct {
	RenderIndex int        `json:"render_index"`
	Source      string     `json:"source"`
	Destination string     `json:"destination"`
	Kind        ActionKind `json:"action"`
	Reason      string     `json:"reason,omitempty"`
}

func formatIndexes(indexes []int) string {
	text := ""
	for position, index := range indexes {
		if position > 0 {
			text += ", "
		}
		text += fmt.Sprintf("#%d", index)
	}
	return text
}
