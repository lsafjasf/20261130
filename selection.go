package replaygate

import (
	"fmt"
	"strings"
)

// Select locks an event to an operator's manual clip choice. A selection made
// by the same operator may be changed; another operator cannot steal the lock.
func (g *Gate) Select(eventID, clipID, operatorID string) (Selection, error) {
	eventID = strings.TrimSpace(eventID)
	clipID = strings.TrimSpace(clipID)
	operatorID = strings.TrimSpace(operatorID)
	if eventID == "" {
		return Selection{}, ErrInvalidEventID
	}
	if clipID == "" {
		return Selection{}, ErrInvalidClipID
	}
	if operatorID == "" {
		return Selection{}, ErrInvalidOperator
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	ev := g.events[eventID]
	if ev == nil {
		return Selection{}, fmt.Errorf("%w: %s", ErrUnknownEvent, eventID)
	}
	clip := ev.clips[clipID]
	if clip == nil {
		return Selection{}, fmt.Errorf("%w: %s", ErrUnknownClip, clipID)
	}
	if ev.selection != nil && ev.selection.OperatorID != operatorID {
		return Selection{}, fmt.Errorf("%w: held by %s", ErrLockedByOther, ev.selection.OperatorID)
	}

	ev.revision++
	ev.selection = &Selection{
		EventID:    eventID,
		ClipID:     clipID,
		OperatorID: operatorID,
		Range:      clip.clip.Range,
		Revision:   ev.revision,
	}
	ev.preparedClipID = clipID
	return *ev.selection, nil
}

// Unlock releases an operator lock. Releasing an unlocked event is idempotent.
// After release the gate re-evaluates accepted, non-late candidates.
func (g *Gate) Unlock(eventID, operatorID string) error {
	eventID = strings.TrimSpace(eventID)
	operatorID = strings.TrimSpace(operatorID)
	if eventID == "" {
		return ErrInvalidEventID
	}
	if operatorID == "" {
		return ErrInvalidOperator
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	ev := g.events[eventID]
	if ev == nil {
		return fmt.Errorf("%w: %s", ErrUnknownEvent, eventID)
	}
	if ev.selection == nil {
		return nil
	}
	if ev.selection.OperatorID != operatorID {
		return fmt.Errorf("%w: held by %s", ErrNotLockOwner, ev.selection.OperatorID)
	}

	ev.selection = nil
	ev.preparedClipID = ev.bestCandidateID()
	ev.revision++
	return nil
}

func newEvent(id string) *eventState {
	return &eventState{
		id:              id,
		groups:          make(map[string]*groupState),
		clips:           make(map[string]*clipState),
		candidates:      make(map[string]bool),
		seenResponseIDs: make(map[string]bool),
	}
}

func duplicateResult(ev *eventState, clipID string) AcceptResult {
	result := AcceptResult{
		EventID:        ev.id,
		ClipID:         clipID,
		Duplicate:      true,
		Locked:         ev.selection != nil,
		PreparedClipID: ev.preparedClipID,
		Revision:       ev.revision,
	}
	if clip := ev.clips[clipID]; clip != nil {
		result.GroupID = clip.clip.GroupID
	}
	return result
}
