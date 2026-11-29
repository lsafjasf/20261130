package fxsend

// Effect consumes the wet (send) signal and returns the effect output.
// Implementations must keep their internal state across calls; the send
// processor never resets or bypasses an effect during a routing change,
// which is what preserves reverb tails and other time-based state.
type Effect interface {
	Process(in float32) float32
}

// Config configures a Send.
type Config struct {
	// InitialMode is the routing mode before the first mode event.
	InitialMode SendMode
	// InitialFader is the fader gain used before the first fader breakpoint.
	InitialFader float32
	// InitialSend is the send gain used before the first send breakpoint.
	InitialSend float32
	// MigrationFrames is the number of sample frames over which a routing
	// change cross-fades between the pre- and post-fader taps. Zero performs
	// an instantaneous (one-sample) change; a positive value produces an
	// audible click-free migration.
	MigrationFrames int64
	// Effect receives the continuous wet stream. It may be nil, in which
	// case Process writes only the wet input into the effect buffer.
	Effect Effect
}

// Send routes one mono channel to one effect. It is a stateful, sample
// accurate processor: the wet stream produced by Process is always a
// continuous signal even while the routing point moves.
type Send struct {
	fader []GainPoint
	send  []GainPoint
	mode  []ModePoint

	effect Effect

	initialMode  SendMode
	initialFader float32
	initialSend  float32
	migrationLen int64

	frame int64

	// preWeight is the weight of the pre-fader tap in [0,1]. The post-fader
	// tap uses 1-preWeight. It ramps toward targetWeight over
	// [migrationStart, migrationStart+migrationLen).
	preWeight    float32
	targetWeight float32
	migrateFrom  float32
	migrationPos int64
	migrating    bool
}

// NewSend builds a send from an automation timeline and configuration.
// The timeline is copied and sorted, so callers may reuse it afterwards.
func NewSend(tl Timeline, cfg Config) *Send {
	s := &Send{
		fader:        normalizeGain(tl.Fader),
		send:         normalizeGain(tl.Send),
		mode:         normalizeMode(tl.Mode),
		effect:       cfg.Effect,
		initialMode:  cfg.InitialMode,
		initialFader: cfg.InitialFader,
		initialSend:  cfg.InitialSend,
		migrationLen: cfg.MigrationFrames,
	}
	if cfg.InitialMode == PostFader {
		s.preWeight = 0
	} else {
		s.preWeight = 1
	}
	s.targetWeight = s.preWeight
	return s
}

func modeWeight(m SendMode) float32 {
	if m == PostFader {
		return 0
	}
	return 1
}

// beginMigration retargets the cross-fade. If a migration is already in
// flight it is re-anchored at the current weight so stacked mode events
// stay smooth instead of jumping back to an old starting point.
func (s *Send) beginMigration(newMode SendMode) {
	target := modeWeight(newMode)
	if target == s.preWeight && !s.migrating {
		return
	}
	s.migrateFrom = s.preWeight
	s.targetWeight = target
	s.migrationPos = 0
	s.migrating = true
}

func (s *Send) updateWeight() {
	_, changed, next := modeAt(s.mode, s.frame, s.initialMode)
	if changed {
		s.beginMigration(next)
	}
	if !s.migrating {
		return
	}
	if s.migrationLen <= 0 {
		s.preWeight = s.targetWeight
		s.migrating = false
		return
	}
	step := s.migrationPos + 1
	if step >= s.migrationLen {
		s.preWeight = s.targetWeight
		s.migrating = false
		return
	}
	t := float32(step) / float32(s.migrationLen)
	s.preWeight = s.migrateFrom + (s.targetWeight-s.migrateFrom)*t
	s.migrationPos = step
}

// Process runs len(dry) frames. dry is the channel signal at the fader
// input. wet receives the signal actually delivered to the effect (the
// continuous send stream); effectOut receives the effect return when an
// Effect is configured, otherwise it mirrors wet. Both slices may alias dry.
func (s *Send) Process(dry, wet, effectOut []float32) {
	n := len(dry)
	for i := 0; i < n; i++ {
		s.updateWeight()

		faderGain := valueAt(s.fader, s.frame, s.initialFader)
		sendGain := valueAt(s.send, s.frame, s.initialSend)

		pre := dry[i]
		post := dry[i] * faderGain
		tap := s.preWeight*pre + (1-s.preWeight)*post
		in := tap * sendGain

		wet[i] = in
		if s.effect != nil {
			effectOut[i] = s.effect.Process(in)
		} else {
			effectOut[i] = in
		}
		s.frame++
	}
}

// Frame returns the number of sample frames processed so far.
func (s *Send) Frame() int64 { return s.frame }

// PreWeight exposes the current cross-fade weight. It is intended for tests
// and metering; the audio path uses the internally tracked value directly.
func (s *Send) PreWeight() float32 { return s.preWeight }
