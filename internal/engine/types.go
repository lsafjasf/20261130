package engine

import "fmt"

// Bus identifies the control surface that originated a request. Both buses
// drive the same physical transition engine.
type Bus string

const (
	BusProgram Bus = "program"
	BusPreview Bus = "preview"
)

func (b Bus) Valid() bool {
	return b == BusProgram || b == BusPreview
}

// Button is the control button associated with a bus request.
func (b Bus) Button() Button {
	if b == BusPreview {
		return ButtonPreviewTransition
	}
	return ButtonProgramTransition
}

// Kind is the visual transition style.
type Kind string

const (
	KindMix  Kind = "mix"
	KindCut  Kind = "cut"
	KindWipe Kind = "wipe"
	KindDip  Kind = "dip"
)

func (k Kind) Valid() bool {
	switch k {
	case KindMix, KindCut, KindWipe, KindDip:
		return true
	}
	return false
}

// Button identifies a physical control surface button.
type Button string

const (
	ButtonProgramTransition Button = "program_transition"
	ButtonPreviewTransition Button = "preview_transition"
	ButtonCancel            Button = "cancel"
)

// AllButtons is the fixed button set recorded on every frame.
var AllButtons = []Button{
	ButtonProgramTransition,
	ButtonPreviewTransition,
	ButtonCancel,
}

// SourceID identifies a video source.
type SourceID string

// Source describes one input to the switcher.
type Source struct {
	ID     SourceID `json:"id"`
	Name   string   `json:"name,omitempty"`
	Online bool     `json:"online"`
}

// Config initializes an Engine.
type Config struct {
	Program         SourceID
	Preview         SourceID
	Sources         []Source
	DefaultDuration int
	// MaxQueue limits pending requests. Zero means unlimited.
	MaxQueue int
}

// Request is one press on a program or preview transition button. If To is
// empty, the current preview source is resolved when the request starts, not
// when it is submitted, so a queued request never captures stale bus state.
type Request struct {
	ID             string   `json:"id,omitempty"`
	Bus            Bus      `json:"bus,omitempty"`
	Kind           Kind     `json:"kind,omitempty"`
	DurationFrames int      `json:"duration_frames,omitempty"`
	To             SourceID `json:"to,omitempty"`
	Operator       string   `json:"operator,omitempty"`
}

// Status is the lifecycle state of a transition request.
type Status string

const (
	StatusQueued    Status = "queued"
	StatusActive    Status = "active"
	StatusCompleted Status = "completed"
	StatusCancelled Status = "cancelled"
	StatusRejected  Status = "rejected"
)

// SubmitResult reports the immediate arbitration decision.
type SubmitResult struct {
	Frame         int    `json:"frame"`
	RequestID     string `json:"request_id"`
	Status        Status `json:"status"`
	QueuePosition int    `json:"queue_position,omitempty"`
	BlockedBy     string `json:"blocked_by,omitempty"`
	Reason        string `json:"reason,omitempty"`
}

// CancelResult reports the immediate cancellation decision.
type CancelResult struct {
	Frame         int      `json:"frame"`
	RequestID     string   `json:"request_id,omitempty"`
	Bus           Bus      `json:"bus,omitempty"`
	Affected      []string `json:"affected,omitempty"`
	Cancelled     bool     `json:"cancelled"`
	CancelledFrom Status   `json:"cancelled_from,omitempty"`
	Reason        string   `json:"reason,omitempty"`
}

// QueueItem is the visible position of a pending request.
type QueueItem struct {
	Position       int    `json:"position"`
	RequestID      string `json:"request_id"`
	Bus            Bus    `json:"bus"`
	Kind           Kind   `json:"kind"`
	SubmittedFrame int    `json:"submitted_frame"`
}

// ActiveState describes the one request currently owning the engine.
type ActiveState struct {
	RequestID      string   `json:"request_id"`
	Bus            Bus      `json:"bus"`
	Kind           Kind     `json:"kind"`
	FromProgram    SourceID `json:"from_program"`
	FromPreview    SourceID `json:"from_preview"`
	To             SourceID `json:"to"`
	ElapsedFrames  int      `json:"elapsed_frames"`
	DurationFrames int      `json:"duration_frames"`
	Progress       float64  `json:"progress"`
}

// Output is what the program output is showing right now.
type Output struct {
	Source SourceID `json:"source,omitempty"`
	From   SourceID `json:"from"`
	To     SourceID `json:"to"`
	Mix    float64  `json:"mix"`
	Black  bool     `json:"black"`
}

// Snapshot is the complete observable state after a frame.
type Snapshot struct {
	Frame       int          `json:"frame"`
	Program     SourceID     `json:"program"`
	Preview     SourceID     `json:"preview"`
	EngineState string       `json:"engine_state"`
	Active      *ActiveState `json:"active,omitempty"`
	Queue       []QueueItem  `json:"queue"`
	Output      Output       `json:"output"`
	Black       bool         `json:"black"`
	BlackReason string       `json:"black_reason,omitempty"`
}

// ButtonRecord is one button press captured during a frame. Every press is
// retained, including rejected and no-op presses.
type ButtonRecord struct {
	Frame     int    `json:"frame"`
	PressID   string `json:"press_id,omitempty"`
	Button    Button `json:"button"`
	RequestID string `json:"request_id,omitempty"`
	TargetID  string `json:"target_id,omitempty"`
	Bus       Bus    `json:"bus,omitempty"`
	Accepted  bool   `json:"accepted"`
	Result    string `json:"result"`
	Reason    string `json:"reason,omitempty"`
}

// Conflict records a request that could not start immediately because the
// engine was already owned. Queuing is a conflict resolution, not a drop.
type Conflict struct {
	Frame      int    `json:"frame"`
	RequestID  string `json:"request_id"`
	BlockedBy  string `json:"blocked_by,omitempty"`
	Resolution string `json:"resolution"`
	Reason     string `json:"reason,omitempty"`
}

// FrameRecord is the audit record for one simulated frame.
type FrameRecord struct {
	Frame        int             `json:"frame"`
	Buttons      map[string]bool `json:"buttons"`
	ButtonEvents []ButtonRecord  `json:"button_events"`
	Started      []string        `json:"started"`
	Completed    []string        `json:"completed"`
	Cancelled    []string        `json:"cancelled"`
	Rejected     []string        `json:"rejected"`
	Conflicts    []Conflict      `json:"conflicts"`
	State        Snapshot        `json:"state"`
}

// RequestRecord is the full lifecycle of one accepted or rejected request.
type RequestRecord struct {
	Sequence       int      `json:"sequence"`
	ID             string   `json:"id"`
	Bus            Bus      `json:"bus"`
	Kind           Kind     `json:"kind"`
	To             SourceID `json:"to,omitempty"`
	ResolvedTo     SourceID `json:"resolved_to,omitempty"`
	Operator       string   `json:"operator,omitempty"`
	DurationFrames int      `json:"duration_frames"`
	SubmittedFrame int      `json:"submitted_frame"`
	StartedFrame   *int     `json:"started_frame"`
	FinishedFrame  *int     `json:"finished_frame"`
	Status         Status   `json:"status"`
	CancelledFrom  Status   `json:"cancelled_from,omitempty"`
	CancelReason   string   `json:"cancel_reason,omitempty"`
	RejectReason   string   `json:"reject_reason,omitempty"`
}

// Summary is a compact integrity report for a scenario run.
type Summary struct {
	Frames          int `json:"frames"`
	Requests        int `json:"requests"`
	Completed       int `json:"completed"`
	Cancelled       int `json:"cancelled"`
	Rejected        int `json:"rejected"`
	QueuedConflicts int `json:"queued_conflicts"`
	BlackFrames     int `json:"black_frames"`
	MaxQueueDepth   int `json:"max_queue_depth"`
}

// Report contains the complete frame-by-frame audit trail.
type Report struct {
	Scenario  string          `json:"scenario,omitempty"`
	FPS       int             `json:"fps,omitempty"`
	Frames    []FrameRecord   `json:"frames"`
	Requests  []RequestRecord `json:"requests"`
	Conflicts []Conflict      `json:"conflicts"`
	Summary   Summary         `json:"summary"`
}

func validateBus(b Bus) error {
	if !b.Valid() {
		return fmt.Errorf("invalid bus %q", b)
	}
	return nil
}

func validateKind(k Kind) error {
	if !k.Valid() {
		return fmt.Errorf("invalid transition kind %q", k)
	}
	return nil
}
