package engine

import "fmt"

// Submit feeds one operator button into the arbiter. It never silently drops
// a valid second request: if the engine is busy the request is queued and a
// conflict record is emitted.
func (e *Engine) Submit(req Request) SubmitResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	frame := e.frameNowLocked()
	pressID := e.pressIDLocked("")
	button := req.Bus.Button()

	rec := &RequestRecord{
		Sequence:       e.nextSeq,
		ID:             req.ID,
		Bus:            req.Bus,
		Kind:           req.Kind,
		To:             req.To,
		Operator:       req.Operator,
		DurationFrames: req.DurationFrames,
		SubmittedFrame: frame,
		Status:         StatusQueued,
	}
	e.nextSeq++

	if rec.Bus == "" {
		rec.Bus = BusProgram
		button = rec.Bus.Button()
	}
	if rec.Kind == "" {
		rec.Kind = KindMix
	}
	if rec.Kind == KindCut {
		rec.DurationFrames = 1
	} else if rec.DurationFrames == 0 {
		rec.DurationFrames = e.defaultDuration
	}
	if rec.ID == "" {
		rec.ID = e.generatedIDLocked()
	}

	if err := validateBus(rec.Bus); err != nil {
		return e.rejectLocked(rec, frame, button, pressID, err.Error(), false)
	}
	if err := validateKind(rec.Kind); err != nil {
		return e.rejectLocked(rec, frame, button, pressID, err.Error(), false)
	}
	if rec.DurationFrames < 1 {
		return e.rejectLocked(rec, frame, button, pressID, "duration must be at least one frame", false)
	}
	if _, exists := e.requests[rec.ID]; exists {
		return e.rejectLocked(rec, frame, button, pressID, "duplicate request id", false)
	}
	if rec.To != "" {
		if _, ok := e.sources[rec.To]; !ok {
			return e.rejectLocked(rec, frame, button, pressID, fmt.Sprintf("target source %q is not declared", rec.To), false)
		}
		if !e.online(rec.To) {
			return e.rejectLocked(rec, frame, button, pressID, fmt.Sprintf("target source %q is offline", rec.To), false)
		}
	}

	if e.active != nil {
		blockedBy := e.active.record.ID
		if e.maxQueue > 0 && len(e.queue) >= e.maxQueue {
			return e.rejectLocked(rec, frame, button, pressID, "transition queue is full", true)
		}
		rec.Status = StatusQueued
		e.requests[rec.ID] = rec
		e.order = append(e.order, rec)
		e.queue = append(e.queue, rec)
		if len(e.queue) > e.maxQueueDepth {
			e.maxQueueDepth = len(e.queue)
		}
		e.recordConflictLocked(Conflict{
			Frame:      frame,
			RequestID:  rec.ID,
			BlockedBy:  blockedBy,
			Resolution: "queued",
			Reason:     "engine already owned",
		})
		e.recordButtonLocked(ButtonRecord{
			Frame:     frame,
			PressID:   pressID,
			Button:    button,
			RequestID: rec.ID,
			Bus:       rec.Bus,
			Accepted:  true,
			Result:    string(StatusQueued),
			Reason:    "queued behind " + blockedBy,
		})
		return SubmitResult{
			Frame:         frame,
			RequestID:     rec.ID,
			Status:        StatusQueued,
			QueuePosition: len(e.queue),
			BlockedBy:     blockedBy,
			Reason:        "engine already owned",
		}
	}

	e.requests[rec.ID] = rec
	e.order = append(e.order, rec)
	if reason := e.activateLocked(rec, frame); reason != "" {
		rec.Status = StatusRejected
		rec.RejectReason = reason
		rec.FinishedFrame = intPtr(frame)
		e.recordRejectedLocked(frame, rec.ID)
		e.recordConflictLocked(Conflict{
			Frame:      frame,
			RequestID:  rec.ID,
			Resolution: "rejected",
			Reason:     reason,
		})
		e.recordButtonLocked(ButtonRecord{
			Frame:     frame,
			PressID:   pressID,
			Button:    button,
			RequestID: rec.ID,
			Bus:       rec.Bus,
			Accepted:  false,
			Result:    string(StatusRejected),
			Reason:    reason,
		})
		return SubmitResult{
			Frame:     frame,
			RequestID: rec.ID,
			Status:    StatusRejected,
			Reason:    reason,
		}
	}

	e.recordButtonLocked(ButtonRecord{
		Frame:     frame,
		PressID:   pressID,
		Button:    button,
		RequestID: rec.ID,
		Bus:       rec.Bus,
		Accepted:  true,
		Result:    string(StatusActive),
	})
	return SubmitResult{
		Frame:     frame,
		RequestID: rec.ID,
		Status:    StatusActive,
	}
}

func (e *Engine) generatedIDLocked() string {
	for {
		e.nextID++
		id := fmt.Sprintf("request-%d", e.nextID)
		if _, exists := e.requests[id]; !exists {
			return id
		}
	}
}

// activateLocked resolves a queued request's target at start time and makes it
// the sole owner. It returns a non-empty rejection reason when the request
// cannot safely run.
func (e *Engine) activateLocked(rec *RequestRecord, frame int) string {
	if e.active != nil {
		return "engine already owned"
	}
	to := rec.To
	if to == "" {
		to = e.preview
	}
	if to == e.program {
		return "target is already on program"
	}
	if !e.online(to) {
		return fmt.Sprintf("target source %q is offline", to)
	}
	rec.ResolvedTo = to
	rec.Status = StatusActive
	rec.StartedFrame = intPtr(frame)
	e.active = &activeTransition{
		record:      rec,
		fromProgram: e.program,
		fromPreview: e.preview,
		to:          to,
		duration:    rec.DurationFrames,
	}
	e.recordStartedLocked(frame, rec.ID)
	return ""
}

func (e *Engine) rejectLocked(rec *RequestRecord, frame int, button Button, pressID, reason string, conflict bool) SubmitResult {
	rec.Status = StatusRejected
	rec.RejectReason = reason
	rec.FinishedFrame = intPtr(frame)
	if _, exists := e.requests[rec.ID]; !exists {
		e.requests[rec.ID] = rec
	}
	e.order = append(e.order, rec)
	e.recordRejectedLocked(frame, rec.ID)
	if conflict {
		e.recordConflictLocked(Conflict{
			Frame:      frame,
			RequestID:  rec.ID,
			Resolution: "rejected",
			Reason:     reason,
		})
	}
	e.recordButtonLocked(ButtonRecord{
		Frame:     frame,
		PressID:   pressID,
		Button:    button,
		RequestID: rec.ID,
		Bus:       rec.Bus,
		Accepted:  false,
		Result:    string(StatusRejected),
		Reason:    reason,
	})
	return SubmitResult{
		Frame:     frame,
		RequestID: rec.ID,
		Status:    StatusRejected,
		Reason:    reason,
	}
}

// Cancel releases a request by ID. Cancelling the owner aborts before commit,
// leaving both buses on their pre-transition sources. A queued request is
// removed without ever owning the engine. Unknown or terminal requests are
// recorded as an explicit no-op rather than disappearing.
func (e *Engine) Cancel(id, reason string) CancelResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	frame := e.frameNowLocked()
	pressID := e.pressIDLocked("")
	return e.cancelByIDLocked(id, reason, frame, pressID)
}

func (e *Engine) cancelByIDLocked(id, reason string, frame int, pressID string) CancelResult {
	if reason == "" {
		reason = "operator cancelled"
	}
	result := CancelResult{Frame: frame, RequestID: id, Reason: reason}

	if e.active != nil && e.active.record.ID == id {
		rec := e.active.record
		rec.Status = StatusCancelled
		rec.CancelledFrom = StatusActive
		rec.CancelReason = reason
		rec.FinishedFrame = intPtr(frame)
		e.active = nil
		e.recordCancelledLocked(frame, rec.ID)
		result.Cancelled = true
		result.CancelledFrom = StatusActive
		result.Affected = []string{rec.ID}
		e.recordButtonLocked(ButtonRecord{
			Frame:    frame,
			PressID:  pressID,
			Button:   ButtonCancel,
			TargetID: rec.ID,
			Bus:      rec.Bus,
			Accepted: true,
			Result:   "cancelled_active",
			Reason:   reason,
		})
		return result
	}

	for i, rec := range e.queue {
		if rec.ID != id {
			continue
		}
		e.queue = append(e.queue[:i], e.queue[i+1:]...)
		rec.Status = StatusCancelled
		rec.CancelledFrom = StatusQueued
		rec.CancelReason = reason
		rec.FinishedFrame = intPtr(frame)
		e.recordCancelledLocked(frame, rec.ID)
		result.Cancelled = true
		result.CancelledFrom = StatusQueued
		result.Affected = []string{rec.ID}
		e.recordButtonLocked(ButtonRecord{
			Frame:    frame,
			PressID:  pressID,
			Button:   ButtonCancel,
			TargetID: rec.ID,
			Bus:      rec.Bus,
			Accepted: true,
			Result:   "cancelled_queued",
			Reason:   reason,
		})
		return result
	}

	rec, ok := e.requests[id]
	switch {
	case !ok:
		result.Reason = "unknown request"
	case rec.Status == StatusCompleted:
		result.Reason = "request already completed"
	case rec.Status == StatusCancelled:
		result.Reason = "request already cancelled"
	case rec.Status == StatusRejected:
		result.Reason = "request was rejected"
	}
	e.recordButtonLocked(ButtonRecord{
		Frame:    frame,
		PressID:  pressID,
		Button:   ButtonCancel,
		TargetID: id,
		Accepted: false,
		Result:   "cancel_noop",
		Reason:   result.Reason,
	})
	return result
}

// CancelBus cancels the active request from a bus and every queued request
// from that bus. It is the "cancel this control surface" rule; requests from
// the other bus remain queued in order.
func (e *Engine) CancelBus(bus Bus, reason string) CancelResult {
	e.mu.Lock()
	defer e.mu.Unlock()

	frame := e.frameNowLocked()
	pressID := e.pressIDLocked("")
	if reason == "" {
		reason = "operator cancelled bus"
	}
	result := CancelResult{Frame: frame, Bus: bus, Reason: reason}

	if e.active != nil && e.active.record.Bus == bus {
		rec := e.active.record
		rec.Status = StatusCancelled
		rec.CancelledFrom = StatusActive
		rec.CancelReason = reason
		rec.FinishedFrame = intPtr(frame)
		e.active = nil
		e.recordCancelledLocked(frame, rec.ID)
		result.Affected = append(result.Affected, rec.ID)
	}

	kept := e.queue[:0]
	for _, rec := range e.queue {
		if rec.Bus != bus {
			kept = append(kept, rec)
			continue
		}
		rec.Status = StatusCancelled
		rec.CancelledFrom = StatusQueued
		rec.CancelReason = reason
		rec.FinishedFrame = intPtr(frame)
		e.recordCancelledLocked(frame, rec.ID)
		result.Affected = append(result.Affected, rec.ID)
	}
	e.queue = kept

	if len(result.Affected) == 0 {
		result.Reason = "no matching request on bus"
	}
	result.Cancelled = len(result.Affected) > 0
	if result.Cancelled && result.Affected[0] != "" {
		result.RequestID = result.Affected[0]
	}
	e.recordButtonLocked(ButtonRecord{
		Frame:    frame,
		PressID:  pressID,
		Button:   ButtonCancel,
		TargetID: result.RequestID,
		Bus:      bus,
		Accepted: result.Cancelled,
		Result:   "cancelled_bus",
		Reason:   reason,
	})
	return result
}
