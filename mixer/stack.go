package mixer

// PushFrame opens a new temporary override level on top of the stack.
// Override mutations made while it is on top are recorded there and are
// discarded together when the frame is popped, restoring the state beneath.
func (e *Engine) PushFrame(name string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.frames = append(e.frames, &Frame{
		Name:     name,
		Channels: make(map[ChannelID]*ChannelState),
	})
}

// PopFrame removes the topmost override frame. It refuses to remove the
// persistent manual frame so the last operator state can never be lost.
func (e *Engine) PopFrame() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.frames) <= 1 {
		return ErrStackUnderflow
	}
	e.frames = e.frames[:len(e.frames)-1]
	return nil
}

// ClearOverrides removes every override frame at once, returning the console to
// its last manual state. It is the safe "operator left the desk" reset and
// never touches the manual frame.
func (e *Engine) ClearOverrides() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	removed := len(e.frames) - 1
	e.frames = e.frames[:1]
	return removed
}

// manualFrame returns the persistent bottom frame. Callers must hold e.mu.
func (e *Engine) manualFrame() *Frame { return e.frames[0] }

// topFrame returns the frame that receives automatic/override mutations.
// With no overrides pushed this is the manual frame itself.
// Callers must hold e.mu.
func (e *Engine) topFrame() *Frame { return e.frames[len(e.frames)-1] }

func (e *Engine) ensureChannel(id ChannelID) (*Frame, *ChannelState, error) {
	if _, ok := e.manualFrame().Channels[id]; !ok {
		return nil, nil, ErrUnknownChannel
	}
	frame := e.topFrame()
	st := frame.stateFor(id)
	if st == nil {
		st = &ChannelState{Mode: PFL}
		frame.Channels[id] = st
	}
	return frame, st, nil
}

// SetSolo records a solo change. Manual console button presses must call the
// SetManualSolo variant so they are remembered across override cycles.
func (e *Engine) SetSolo(id ChannelID, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, st, err := e.ensureChannel(id)
	if err != nil {
		return err
	}
	st.Solo = boolPtr(on)
	return nil
}

// SetMute records a mute change on the current top frame.
func (e *Engine) SetMute(id ChannelID, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, st, err := e.ensureChannel(id)
	if err != nil {
		return err
	}
	st.Mute = boolPtr(on)
	return nil
}

// SetSoloMode selects PFL or AFL monitoring for a channel.
func (e *Engine) SetSoloMode(id ChannelID, mode SoloMode) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, st, err := e.ensureChannel(id)
	if err != nil {
		return err
	}
	st.Mode = mode
	return nil
}

// SetSoloSafe marks a channel as solo-safe: it remains audible even when a
// destructive solo is active on another channel.
func (e *Engine) SetSoloSafe(id ChannelID, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, st, err := e.ensureChannel(id)
	if err != nil {
		return err
	}
	st.SoloSafe = boolPtr(on)
	return nil
}

// SetTalkback engages or releases talkback on the current top frame.
// Talkback is routed to monitor/aux destinations only, never to program.
func (e *Engine) SetTalkback(on bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.topFrame().Talkback = boolPtr(on)
}

// SetManualSolo writes a solo change into the persistent manual frame so it
// survives push/pop cycles and becomes the restored "last human" state.
func (e *Engine) SetManualSolo(id ChannelID, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.manualFrame().Channels[id]
	if !ok {
		return ErrUnknownChannel
	}
	st.Solo = boolPtr(on)
	return nil
}

// SetManualMute writes a mute change into the persistent manual frame.
func (e *Engine) SetManualMute(id ChannelID, on bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	st, ok := e.manualFrame().Channels[id]
	if !ok {
		return ErrUnknownChannel
	}
	st.Mute = boolPtr(on)
	return nil
}
