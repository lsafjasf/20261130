package replaygate

import (
	"errors"
	"fmt"
)

// DefaultToleranceFrames is the default allowed drift between two trigger
// ranges that should be treated as the same replay request. Broadcast replay
// systems commonly re-send a trigger around the same goal with a frame or two
// of difference.
const DefaultToleranceFrames int64 = 2

var (
	ErrInvalidEventID  = errors.New("replaygate: event id is required")
	ErrInvalidOperator = errors.New("replaygate: operator id is required")
	ErrInvalidClipID   = errors.New("replaygate: clip id is required")
	ErrInvalidRange    = errors.New("replaygate: out point must not be before in point")
	ErrInvalidConfig   = errors.New("replaygate: tolerance must not be negative")
	ErrUnknownEvent    = errors.New("replaygate: unknown event")
	ErrUnknownTrigger  = errors.New("replaygate: unknown trigger")
	ErrUnknownClip     = errors.New("replaygate: unknown clip")
	ErrRangeMismatch   = errors.New("replaygate: clip range does not match trigger")
	ErrLockedByOther   = errors.New("replaygate: event is locked by another operator")
	ErrNotLockOwner    = errors.New("replaygate: operator does not own the lock")
)

// Range is a closed frame interval [In, Out]. Out may equal In for a
// single-frame replay.
type Range struct {
	In  int64 `json:"in"`
	Out int64 `json:"out"`
}

// Validate reports whether the range is structurally usable.
func (r Range) Validate() error {
	if r.Out < r.In {
		return fmt.Errorf("%w: in=%d out=%d", ErrInvalidRange, r.In, r.Out)
	}
	return nil
}

func (r Range) distance(other Range) int64 {
	return abs64(r.In-other.In) + abs64(r.Out-other.Out)
}

func (r Range) withinTolerance(other Range, tolerance int64) bool {
	return abs64(r.In-other.In) <= tolerance && abs64(r.Out-other.Out) <= tolerance
}

// Config controls range coalescing. A zero Tolerance means exact matches
// only; use DefaultToleranceFrames for the normal broadcast default.
type Config struct {
	Tolerance int64 `json:"tolerance_frames"`
}

// TriggerRequest asks the replay server for one clip.
type TriggerRequest struct {
	EventID    string `json:"event_id"`
	Range      Range  `json:"range"`
	OperatorID string `json:"operator_id,omitempty"`
}

// TriggerResult is returned for every Trigger call, including retries.
type TriggerResult struct {
	EventID        string `json:"event_id"`
	GroupID        string `json:"group_id"`
	IdempotencyKey string `json:"idempotency_key"`
	Range          Range  `json:"range"`
	Dispatch       bool   `json:"dispatch"`
	Duplicate      bool   `json:"duplicate"`
	TriggerCount   int    `json:"trigger_count"`
	Revision       int64  `json:"revision"`
}

// ClipResponse is a clip returned by the replay server. TriggerID is optional
// when the range still identifies exactly one known trigger group.
type ClipResponse struct {
	EventID    string `json:"event_id"`
	TriggerID  string `json:"trigger_id,omitempty"`
	ResponseID string `json:"response_id,omitempty"`
	ClipID     string `json:"clip_id"`
	Range      Range  `json:"range"`
	OperatorID string `json:"operator_id,omitempty"`
}

// AcceptResult explains what happened to a server response. Recorded is true
// when a new response was retained for audit, even if the operator lock
// prevented it from becoming the prepared clip.
type AcceptResult struct {
	EventID        string `json:"event_id"`
	GroupID        string `json:"group_id"`
	ClipID         string `json:"clip_id"`
	Recorded       bool   `json:"recorded"`
	Duplicate      bool   `json:"duplicate"`
	Locked         bool   `json:"locked"`
	Changed        bool   `json:"changed"`
	PreparedClipID string `json:"prepared_clip_id,omitempty"`
	Revision       int64  `json:"revision"`
}

// Selection is a manual operator choice. It also owns the event lock.
type Selection struct {
	EventID    string `json:"event_id"`
	ClipID     string `json:"clip_id"`
	OperatorID string `json:"operator_id"`
	Range      Range  `json:"range"`
	Revision   int64  `json:"revision"`
}

// Clip is one received server clip.
type Clip struct {
	ClipID      string `json:"clip_id"`
	ResponseID  string `json:"response_id,omitempty"`
	GroupID     string `json:"group_id"`
	Range       Range  `json:"range"`
	AcceptedSeq int64  `json:"accepted_seq"`
	Late        bool   `json:"late"`
}

// TriggerGroup is the idempotent unit for one event and one normalized range.
type TriggerGroup struct {
	GroupID      string `json:"group_id"`
	Range        Range  `json:"range"`
	TriggerCount int    `json:"trigger_count"`
	DispatchSeq  int64  `json:"dispatch_seq"`
}

// LateResponse records a response that arrived after the operator lock.
type LateResponse struct {
	ClipID     string `json:"clip_id"`
	ResponseID string `json:"response_id,omitempty"`
	GroupID    string `json:"group_id"`
	Range      Range  `json:"range"`
	Seq        int64  `json:"seq"`
}

// EventSnapshot is a copy-safe view of one event.
type EventSnapshot struct {
	EventID               string         `json:"event_id"`
	Groups                []TriggerGroup `json:"groups"`
	Clips                 []Clip         `json:"clips"`
	PreparedClipID        string         `json:"prepared_clip_id,omitempty"`
	PreparedRange         *Range         `json:"prepared_range,omitempty"`
	Manual                bool           `json:"manual"`
	Locked                bool           `json:"locked"`
	LockedBy              string         `json:"locked_by,omitempty"`
	Selection             *Selection     `json:"selection,omitempty"`
	LateResponses         []LateResponse `json:"late_responses,omitempty"`
	TriggerCount          int            `json:"trigger_count"`
	DuplicateTriggerCount int            `json:"duplicate_trigger_count"`
	Revision              int64          `json:"revision"`
}

// PreparedReplay is the single clip currently intended for playout.
type PreparedReplay struct {
	EventID  string `json:"event_id"`
	ClipID   string `json:"clip_id"`
	Range    Range  `json:"range"`
	Manual   bool   `json:"manual"`
	LockedBy string `json:"locked_by,omitempty"`
}

// Snapshot is a deterministic view of the whole gate.
type Snapshot struct {
	Tolerance int64            `json:"tolerance_frames"`
	Events    []EventSnapshot  `json:"events"`
	Prepared  []PreparedReplay `json:"prepared"`
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}
