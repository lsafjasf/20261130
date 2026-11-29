package mixer

// ChannelRoute describes one channel's contribution to an evaluated bus.
type ChannelRoute struct {
	Channel ChannelID
	// Audible is false when the channel is excluded from this bus (muted on
	// program, or filtered out by a destructive solo on monitor).
	Audible bool
	// Level is the unity routing gain applied by the state machine. Real
	// fader gains live downstream; 1.0 means "pass", 0.0 means "cut".
	Level float64
	// Reason explains why the channel is audible or cut, for logging/tests.
	Reason string
}

// BusMix is the evaluated routing for a destination bus.
type BusMix struct {
	Bus          string
	SoloActive   bool
	Talkback     bool
	Routes       map[ChannelID]ChannelRoute
	audibleCount int
}

// AudibleCount returns how many channels are routed into the bus.
func (m BusMix) AudibleCount() int { return m.audibleCount }

const (
	reasonNormal      = "normal routing"
	reasonMuted       = "muted"
	reasonSoloCut     = "cut by destructive solo"
	reasonSoloPFL     = "solo PFL (pre-fade, mute ignored)"
	reasonSoloAFLMute = "solo AFL but channel muted"
	reasonSoloAFL     = "solo AFL"
	reasonSoloSafe    = "solo-safe channel retained"
)

// ProgramMix evaluates the on-air program bus. It depends exclusively on the
// effective mute state: solo and talkback are structurally invisible here, so
// a monitor solo can never be mixed into the program output.
func (e *Engine) ProgramMix() BusMix {
	e.mu.RLock()
	defer e.mu.RUnlock()

	mix := BusMix{
		Bus:      "program",
		Routes:   make(map[ChannelID]ChannelRoute),
		Talkback: false, // talkback is hard-wired out of program
	}
	for id := range e.frames[0].Channels {
		muted := resolveBoolLocked(e.frames, id, func(s *ChannelState) *bool { return s.Mute })
		route := ChannelRoute{Channel: id, Level: 1.0, Reason: reasonNormal}
		if muted {
			route = ChannelRoute{Channel: id, Level: 0.0, Reason: reasonMuted}
		}
		route.Audible = route.Level > 0
		if route.Audible {
			mix.audibleCount++
		}
		mix.Routes[id] = route
	}
	return mix
}

// MonitorMix evaluates the monitor/headphone bus. When any channel is soloed
// it applies destructive solo: only soloed channels (and solo-safe channels)
// remain audible. PFL ignores mute; AFL honors it. With no solo active the
// monitor bus mirrors the program routing minus talkback handling.
func (e *Engine) MonitorMix() BusMix {
	e.mu.RLock()
	defer e.mu.RUnlock()

	frames := e.frames
	soloActive := false
	for id := range frames[0].Channels {
		if resolveSoloLocked(frames, id) {
			soloActive = true
			break
		}
	}

	mix := BusMix{
		Bus:        "monitor",
		SoloActive: soloActive,
		Talkback:   resolveTalkbackLocked(frames),
		Routes:     make(map[ChannelID]ChannelRoute),
	}

	for id := range frames[0].Channels {
		solo := resolveSoloLocked(frames, id)
		muted := resolveBoolLocked(frames, id, func(s *ChannelState) *bool { return s.Mute })
		safe := resolveBoolLocked(frames, id, func(s *ChannelState) *bool { return s.SoloSafe })

		var route ChannelRoute
		switch {
		case soloActive && solo && modeForLocked(frames, id) == PFL:
			// Pre-fade listen: even a muted channel is heard pre-mute.
			route = ChannelRoute{id, true, 1.0, reasonSoloPFL}
		case soloActive && solo && muted:
			route = ChannelRoute{id, false, 0.0, reasonSoloAFLMute}
		case soloActive && solo:
			route = ChannelRoute{id, true, 1.0, reasonSoloAFL}
		case soloActive && safe && !muted:
			route = ChannelRoute{id, true, 1.0, reasonSoloSafe}
		case soloActive:
			route = ChannelRoute{id, false, 0.0, reasonSoloCut}
		case muted:
			route = ChannelRoute{id, false, 0.0, reasonMuted}
		default:
			route = ChannelRoute{id, true, 1.0, reasonNormal}
		}
		if route.Audible {
			mix.audibleCount++
		}
		mix.Routes[id] = route
	}
	return mix
}

func resolveBoolLocked(frames []*Frame, id ChannelID, pick func(*ChannelState) *bool) bool {
	for i := len(frames) - 1; i >= 0; i-- {
		if st := frames[i].stateFor(id); st != nil {
			if v := pick(st); v != nil {
				return *v
			}
		}
	}
	return false
}

func modeForLocked(frames []*Frame, id ChannelID) SoloMode {
	for i := len(frames) - 1; i >= 0; i-- {
		if st := frames[i].stateFor(id); st != nil {
			return st.Mode
		}
	}
	return PFL
}

func resolveTalkbackLocked(frames []*Frame) bool {
	for i := len(frames) - 1; i >= 0; i-- {
		if frames[i].Talkback != nil {
			return *frames[i].Talkback
		}
	}
	return false
}
