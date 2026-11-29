package mixer

import (
	"errors"
	"sync"
)

// ErrUnknownChannel is returned when an operation references a channel that
// was never registered with the engine.
var ErrUnknownChannel = errors.New("mixer: unknown channel")

// ErrStackUnderflow is returned when PopFrame is called on a stack that only
// contains the persistent manual frame, which must never be removed.
var ErrStackUnderflow = errors.New("mixer: cannot pop the manual frame")

// SoloMode selects how a soloed channel is fed into the monitor bus.
type SoloMode int

const (
	// PFL (Pre-Fade Listen) routes the channel at unity regardless of its
	// fader or mute state.
	PFL SoloMode = iota
	// AFL (After-Fade Listen) routes the channel post-fader and honors its
	// effective mute state.
	AFL
)

// ChannelID identifies a single input channel on the console.
type ChannelID string

// ChannelState is the per-channel state stored inside a stack frame.
// The pointer fields distinguish "unchanged by this layer" (nil) from an
// explicit false, which is required for correct nested overrides.
type ChannelState struct {
	Solo     *bool
	Mute     *bool
	SoloSafe *bool
	Mode     SoloMode
}

// Frame is one level of the state stack. Frame 0 is always the persistent
// manual frame that holds the last operator-set state; every subsequent frame
// is a temporary override (automation, snapshot preview, talkback, ...).
type Frame struct {
	Name     string
	Channels map[ChannelID]*ChannelState
	// Talkback, when non-nil, overrides the talkback flag of all deeper
	// frames while this frame is on top.
	Talkback *bool
}

// Engine owns the multi-level solo / mute / talkback state stack. All exported
// methods are safe for concurrent use.
type Engine struct {
	mu     sync.RWMutex
	frames []*Frame
}

func boolPtr(v bool) *bool { return &v }

// NewEngine creates an engine whose stack contains exactly one persistent
// manual frame pre-populated with every channel in its default (not soloed,
// not muted, not solo-safe, PFL) state.
func NewEngine(channels ...ChannelID) *Engine {
	manual := &Frame{
		Name:     "manual",
		Channels: make(map[ChannelID]*ChannelState, len(channels)),
		Talkback: boolPtr(false),
	}
	for _, id := range channels {
		manual.Channels[id] = &ChannelState{
			Solo:     boolPtr(false),
			Mute:     boolPtr(false),
			SoloSafe: boolPtr(false),
			Mode:     PFL,
		}
	}
	return &Engine{frames: []*Frame{manual}}
}

// Depth returns the number of frames currently on the stack, including the
// persistent manual frame.
func (e *Engine) Depth() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.frames)
}

// Channels returns the IDs known to the engine.
func (e *Engine) Channels() []ChannelID {
	e.mu.RLock()
	defer e.mu.RUnlock()
	ids := make([]ChannelID, 0, len(e.frames[0].Channels))
	for id := range e.frames[0].Channels {
		ids = append(ids, id)
	}
	return ids
}

func (f *Frame) stateFor(id ChannelID) *ChannelState {
	if f.Channels == nil {
		return nil
	}
	return f.Channels[id]
}
