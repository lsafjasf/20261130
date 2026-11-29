package engine

func stringsOrEmpty(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func eventsOrEmpty(v []ButtonRecord) []ButtonRecord {
	if v == nil {
		return []ButtonRecord{}
	}
	return v
}

func conflictsOrEmpty(v []Conflict) []Conflict {
	if v == nil {
		return []Conflict{}
	}
	return v
}

// Step advances the engine by one frame and returns the complete audit record
// for that frame. At most one transition advances per call.
func (e *Engine) Step() FrameRecord {
	e.mu.Lock()
	defer e.mu.Unlock()

	frame := e.nextFrame
	if e.active == nil && len(e.queue) > 0 {
		e.startNextLocked(frame)
	}
	if e.active != nil {
		e.active.elapsed++
		if e.active.elapsed >= e.active.duration {
			e.finishActiveLocked(frame)
		}
	}

	snap := e.snapshotLocked(frame)
	record := FrameRecord{
		Frame:        frame,
		Buttons:      e.copyButtonsLocked(frame),
		ButtonEvents: eventsOrEmpty(e.frameEvents[frame]),
		Started:      stringsOrEmpty(e.frameStarted[frame]),
		Completed:    stringsOrEmpty(e.frameCompleted[frame]),
		Cancelled:    stringsOrEmpty(e.frameCancelled[frame]),
		Rejected:     stringsOrEmpty(e.frameRejected[frame]),
		Conflicts:    conflictsOrEmpty(e.frameConflicts[frame]),
		State:        snap,
	}
	e.frames = append(e.frames, record)
	e.nextFrame++

	delete(e.frameButtons, frame)
	delete(e.frameEvents, frame)
	delete(e.frameConflicts, frame)
	delete(e.frameStarted, frame)
	delete(e.frameCompleted, frame)
	delete(e.frameCancelled, frame)
	delete(e.frameRejected, frame)

	return cloneFrameRecord(record)
}

func (e *Engine) copyButtonsLocked(frame int) map[string]bool {
	out := make(map[string]bool, len(AllButtons))
	for _, button := range AllButtons {
		out[string(button)] = false
	}
	for button, pressed := range e.frameButtons[frame] {
		out[string(button)] = pressed
	}
	return out
}

// startNextLocked tries queued requests in FIFO order. A request whose target
// became invalid is explicitly rejected and the next item is tried, so a bad
// queue head cannot deadlock the engine.
func (e *Engine) startNextLocked(frame int) {
	for len(e.queue) > 0 && e.active == nil {
		rec := e.queue[0]
		e.queue = e.queue[1:]
		if reason := e.activateLocked(rec, frame); reason == "" {
			return
		} else {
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
		}
	}
}

// finishActiveLocked is the only commit point. Program and preview are changed
// under the same lock, so no observer can see a half-swapped bus pair.
func (e *Engine) finishActiveLocked(frame int) {
	a := e.active
	if a == nil {
		return
	}
	if !e.online(a.to) {
		rec := a.record
		rec.Status = StatusCancelled
		rec.CancelledFrom = StatusActive
		rec.CancelReason = "target source went offline before commit"
		rec.FinishedFrame = intPtr(frame)
		e.active = nil
		e.recordCancelledLocked(frame, rec.ID)
		e.recordConflictLocked(Conflict{
			Frame:      frame,
			RequestID:  rec.ID,
			Resolution: "rolled_back",
			Reason:     rec.CancelReason,
		})
		return
	}

	e.program = a.to
	if a.to == a.fromPreview {
		e.preview = a.fromProgram
	}
	a.record.Status = StatusCompleted
	a.record.FinishedFrame = intPtr(frame)
	e.recordCompletedLocked(frame, a.record.ID)
	e.active = nil
}
