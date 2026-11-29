package replaygate

import (
	"fmt"
	"strings"
	"sync"
)

// Gate serializes replay triggers, server responses, and operator selections.
// All public methods are safe for concurrent use.
type Gate struct {
	mu        sync.Mutex
	tolerance int64
	seq       int64
	events    map[string]*eventState
}

type eventState struct {
	id                string
	groups            map[string]*groupState
	groupOrder        []string
	clips             map[string]*clipState
	candidates        map[string]bool
	seenResponseIDs   map[string]bool
	late              []LateResponse
	selection         *Selection
	preparedClipID    string
	triggerCount      int
	duplicateTriggers int
	revision          int64
}

type groupState struct {
	id          string
	rng         Range
	triggers    int
	dispatchSeq int64
}

type clipState struct {
	clip      Clip
	candidate bool
}

// New returns a gate using DefaultToleranceFrames.
func New() *Gate {
	return &Gate{
		tolerance: DefaultToleranceFrames,
		events:    make(map[string]*eventState),
	}
}

// NewWithConfig returns a gate with an explicit tolerance. A zero tolerance
// means ranges must match exactly.
func NewWithConfig(cfg Config) (*Gate, error) {
	if cfg.Tolerance < 0 {
		return nil, fmt.Errorf("%w: %d", ErrInvalidConfig, cfg.Tolerance)
	}
	return &Gate{
		tolerance: cfg.Tolerance,
		events:    make(map[string]*eventState),
	}, nil
}

// Tolerance returns the configured range drift in frames.
func (g *Gate) Tolerance() int64 {
	return g.tolerance
}

// Trigger records a replay request. Repeats of the same event and normalized
// in/out range return the existing group with Dispatch=false.
func (g *Gate) Trigger(req TriggerRequest) (TriggerResult, error) {
	eventID := strings.TrimSpace(req.EventID)
	if eventID == "" {
		return TriggerResult{}, ErrInvalidEventID
	}
	if err := req.Range.Validate(); err != nil {
		return TriggerResult{}, err
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if g.events == nil {
		g.events = make(map[string]*eventState)
	}
	ev := g.events[eventID]
	if ev == nil {
		ev = newEvent(eventID)
		g.events[eventID] = ev
	}

	ev.triggerCount++
	if existing := nearestGroup(ev, req.Range, g.tolerance); existing != nil {
		existing.triggers++
		ev.duplicateTriggers++
		ev.revision++
		return TriggerResult{
			EventID:        eventID,
			GroupID:        existing.id,
			IdempotencyKey: existing.id,
			Range:          existing.rng,
			Dispatch:       false,
			Duplicate:      true,
			TriggerCount:   existing.triggers,
			Revision:       ev.revision,
		}, nil
	}

	groupID := makeGroupID(eventID, req.Range)
	g.seq++
	group := &groupState{
		id:          groupID,
		rng:         req.Range,
		triggers:    1,
		dispatchSeq: g.seq,
	}
	ev.groups[groupID] = group
	ev.groupOrder = append(ev.groupOrder, groupID)
	ev.revision++

	return TriggerResult{
		EventID:        eventID,
		GroupID:        groupID,
		IdempotencyKey: groupID,
		Range:          req.Range,
		Dispatch:       true,
		Duplicate:      false,
		TriggerCount:   1,
		Revision:       ev.revision,
	}, nil
}

// AcceptClip records one replay-server response. If an operator lock exists,
// the response is retained for audit but cannot replace the manual selection.
func (g *Gate) AcceptClip(resp ClipResponse) (AcceptResult, error) {
	eventID := strings.TrimSpace(resp.EventID)
	clipID := strings.TrimSpace(resp.ClipID)
	if eventID == "" {
		return AcceptResult{}, ErrInvalidEventID
	}
	if clipID == "" {
		return AcceptResult{}, ErrInvalidClipID
	}
	if err := resp.Range.Validate(); err != nil {
		return AcceptResult{}, err
	}
	resp.TriggerID = strings.TrimSpace(resp.TriggerID)

	g.mu.Lock()
	defer g.mu.Unlock()

	ev := g.events[eventID]
	if ev == nil {
		return AcceptResult{}, fmt.Errorf("%w: %s", ErrUnknownEvent, eventID)
	}

	if responseID := strings.TrimSpace(resp.ResponseID); responseID != "" && ev.seenResponseIDs[responseID] {
		return duplicateResult(ev, clipID), nil
	}
	if _, exists := ev.clips[clipID]; exists {
		if responseID := strings.TrimSpace(resp.ResponseID); responseID != "" {
			ev.seenResponseIDs[responseID] = true
		}
		return duplicateResult(ev, clipID), nil
	}

	group, err := matchResponseGroup(ev, resp, g.tolerance)
	if err != nil {
		return AcceptResult{}, err
	}

	g.seq++
	record := Clip{
		ClipID:      clipID,
		ResponseID:  strings.TrimSpace(resp.ResponseID),
		GroupID:     group.id,
		Range:       resp.Range,
		AcceptedSeq: g.seq,
		Late:        ev.selection != nil,
	}
	ev.clips[clipID] = &clipState{clip: record, candidate: ev.selection == nil}
	if record.ResponseID != "" {
		ev.seenResponseIDs[record.ResponseID] = true
	}

	result := AcceptResult{
		EventID:  eventID,
		GroupID:  group.id,
		ClipID:   clipID,
		Recorded: true,
		Locked:   ev.selection != nil,
	}

	if ev.selection != nil {
		ev.late = append(ev.late, LateResponse{
			ClipID:     record.ClipID,
			ResponseID: record.ResponseID,
			GroupID:    record.GroupID,
			Range:      record.Range,
			Seq:        record.AcceptedSeq,
		})
		result.PreparedClipID = ev.preparedClipID
		ev.revision++
		result.Revision = ev.revision
		return result, nil
	}

	ev.candidates[clipID] = true
	oldPrepared := ev.preparedClipID
	ev.preparedClipID = ev.bestCandidateID()
	result.Changed = oldPrepared != ev.preparedClipID
	result.PreparedClipID = ev.preparedClipID
	ev.revision++
	result.Revision = ev.revision
	return result, nil
}
