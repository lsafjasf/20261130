package mixer

// EffectiveState is the fully resolved state of a channel after every stack
// frame has been merged from bottom to top (the topmost non-nil value wins).
type EffectiveState struct {
	Channel  ChannelID
	Solo     bool
	Mute     bool
	SoloSafe bool
	Mode     SoloMode
}

// EffectiveState resolves a single channel by walking the stack from top to
// bottom, taking the first explicit value found for each field.
func (e *Engine) EffectiveState(id ChannelID) (EffectiveState, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	if _, ok := e.frames[0].Channels[id]; !ok {
		return EffectiveState{}, ErrUnknownChannel
	}
	out := EffectiveState{Channel: id, Mode: PFL}
	soloSet, muteSet, safeSet := false, false, false
	modeSet := false
	for i := len(e.frames) - 1; i >= 0; i-- {
		st := e.frames[i].stateFor(id)
		if st == nil {
			continue
		}
		if !soloSet && st.Solo != nil {
			out.Solo = *st.Solo
			soloSet = true
		}
		if !muteSet && st.Mute != nil {
			out.Mute = *st.Mute
			muteSet = true
		}
		if !safeSet && st.SoloSafe != nil {
			out.SoloSafe = *st.SoloSafe
			safeSet = true
		}
		// Mode has no nil representation, so the topmost frame that
		// mentions the channel owns it; walking top-to-bottom, the first
		// mention wins.
		if !modeSet {
			out.Mode = st.Mode
			modeSet = true
		}
	}
	return out, nil
}

// EffectiveTalkback reports whether talkback is currently engaged, with the
// topmost frame that explicitly sets the flag winning.
func (e *Engine) EffectiveTalkback() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for i := len(e.frames) - 1; i >= 0; i-- {
		if e.frames[i].Talkback != nil {
			return *e.frames[i].Talkback
		}
	}
	return false
}

// ManualState returns a copy of the persistent manual state for a channel,
// i.e. the last operator-set state that overrides restore to.
func (e *Engine) ManualState(id ChannelID) (ChannelState, error) {
	e.mu.RLock()
	defer e.mu.RUnlock()
	st, ok := e.frames[0].Channels[id]
	if !ok {
		return ChannelState{}, ErrUnknownChannel
	}
	return cloneState(st), nil
}

// AnySoloActive reports whether at least one channel is effectively soloed.
func (e *Engine) AnySoloActive() bool {
	e.mu.RLock()
	defer e.mu.RUnlock()
	for id := range e.frames[0].Channels {
		if resolveSoloLocked(e.frames, id) {
			return true
		}
	}
	return false
}

func resolveSoloLocked(frames []*Frame, id ChannelID) bool {
	for i := len(frames) - 1; i >= 0; i-- {
		if st := frames[i].stateFor(id); st != nil && st.Solo != nil {
			return *st.Solo
		}
	}
	return false
}

func cloneState(st *ChannelState) ChannelState {
	cp := ChannelState{Mode: st.Mode}
	if st.Solo != nil {
		v := *st.Solo
		cp.Solo = &v
	}
	if st.Mute != nil {
		v := *st.Mute
		cp.Mute = &v
	}
	if st.SoloSafe != nil {
		v := *st.SoloSafe
		cp.SoloSafe = &v
	}
	return cp
}
