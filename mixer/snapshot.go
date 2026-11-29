package mixer

// Snapshot is an immutable point-in-time view of the whole console.
type Snapshot struct {
	Depth      int
	Talkback   bool
	Channels   map[ChannelID]EffectiveState
	FrameNames []string
}

// Snapshot evaluates the full console state and both output buses in one
// consistent critical section, useful for diagnostics and assertions.
func (e *Engine) Snapshot() Snapshot {
	e.mu.RLock()
	defer e.mu.RUnlock()

	snap := Snapshot{
		Depth:      len(e.frames),
		Talkback:   resolveTalkbackLocked(e.frames),
		Channels:   make(map[ChannelID]EffectiveState),
		FrameNames: make([]string, len(e.frames)),
	}
	for i, f := range e.frames {
		snap.FrameNames[i] = f.Name
	}
	for id := range e.frames[0].Channels {
		snap.Channels[id] = EffectiveState{
			Channel:  id,
			Solo:     resolveSoloLocked(e.frames, id),
			Mute:     resolveBoolLocked(e.frames, id, muteField),
			SoloSafe: resolveBoolLocked(e.frames, id, safeField),
			Mode:     modeForLocked(e.frames, id),
		}
	}
	return snap
}

func muteField(s *ChannelState) *bool { return s.Mute }
func safeField(s *ChannelState) *bool { return s.SoloSafe }
