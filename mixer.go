package vca

import (
	"fmt"
	"math"
	"sync"
)

// Mixer composes live channel and VCA faders against an immutable topology.
//
// Mixer is safe for concurrent use. Use ProcessSample when a set of fader
// changes and the resulting frame must be observed atomically.
type Mixer struct {
	snapshot *Snapshot

	mu       sync.RWMutex
	channels map[ChannelID]float64
	groups   map[GroupID]float64
}

// NewMixer creates a mixer with all faders initialized to unity gain.
func NewMixer(snapshot *Snapshot) (*Mixer, error) {
	if snapshot == nil {
		return nil, ErrNilSnapshot
	}
	mixer := &Mixer{
		snapshot: snapshot,
		channels: make(map[ChannelID]float64, len(snapshot.channels)),
		groups:   make(map[GroupID]float64, len(snapshot.groups)),
	}
	for _, channel := range snapshot.channels {
		mixer.channels[channel] = 1
	}
	for _, group := range snapshot.groups {
		mixer.groups[group] = 1
	}
	return mixer, nil
}

// Topology returns the immutable membership snapshot used by the mixer.
func (m *Mixer) Topology() *Snapshot {
	return m.snapshot
}

// SetChannelFader changes one channel's direct fader.
func (m *Mixer) SetChannelFader(channel ChannelID, gain float64) error {
	return m.Apply(GainUpdate{Channels: map[ChannelID]float64{channel: gain}})
}

// SetVCAFader changes one VCA group's direct fader.
func (m *Mixer) SetVCAFader(group GroupID, gain float64) error {
	return m.Apply(GainUpdate{VCAs: map[GroupID]float64{group: gain}})
}

// Apply atomically changes a set of channel and VCA faders.
//
// The update is all-or-nothing: if any ID is unknown or any gain is invalid,
// no fader is changed.
func (m *Mixer) Apply(update GainUpdate) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyLocked(update)
}

// Gains computes the current composed gain for every channel and VCA.
func (m *Mixer) Gains() GainFrame {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.frameLocked()
}

// ProcessSample atomically applies an optional fader update and returns the
// composed gain frame used by that audio sample.
//
// A nil update emits the current frame without changing any fader. This method
// is the preferred entry point in an audio callback because no unrelated fader
// update can be interleaved between applying update and composing the frame.
func (m *Mixer) ProcessSample(update *GainUpdate) (GainFrame, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if update != nil {
		if err := m.applyLocked(*update); err != nil {
			return GainFrame{}, err
		}
	}
	return m.frameLocked(), nil
}

// ProcessSamples processes one update per sample in order.
//
// If an update is invalid, the frames already produced are returned together
// with the error. Later updates are not applied.
func (m *Mixer) ProcessSamples(updates []GainUpdate) ([]GainFrame, error) {
	frames := make([]GainFrame, 0, len(updates))
	for i := range updates {
		frame, err := m.ProcessSample(&updates[i])
		if err != nil {
			return frames, fmt.Errorf("sample %d: %w", i, err)
		}
		frames = append(frames, frame)
	}
	return frames, nil
}

func (m *Mixer) applyLocked(update GainUpdate) error {
	for channel, gain := range update.Channels {
		if _, exists := m.snapshot.channelSet[channel]; !exists {
			return fmt.Errorf("%w: %q", ErrUnknownChannel, channel)
		}
		if !validGain(gain) {
			return fmt.Errorf("%w: channel %q=%v", ErrInvalidGain, channel, gain)
		}
	}
	for group, gain := range update.VCAs {
		if _, exists := m.snapshot.groupSet[group]; !exists {
			return fmt.Errorf("%w: %q", ErrUnknownVCA, group)
		}
		if !validGain(gain) {
			return fmt.Errorf("%w: VCA %q=%v", ErrInvalidGain, group, gain)
		}
	}

	for channel, gain := range update.Channels {
		m.channels[channel] = gain
	}
	for group, gain := range update.VCAs {
		m.groups[group] = gain
	}
	return nil
}

func (m *Mixer) frameLocked() GainFrame {
	frame := GainFrame{
		Channels: make(map[ChannelID]float64, len(m.snapshot.channels)),
		VCAs:     make(map[GroupID]float64, len(m.snapshot.groups)),
	}

	for _, group := range m.snapshot.groups {
		gain := m.groups[group]
		for _, parent := range m.snapshot.controllingGroups[group] {
			gain *= m.groups[parent]
		}
		frame.VCAs[group] = gain
	}
	for _, channel := range m.snapshot.channels {
		gain := m.channels[channel]
		for _, group := range m.snapshot.controlling[channel] {
			gain *= m.groups[group]
		}
		frame.Channels[channel] = gain
	}
	return frame
}

func validGain(gain float64) bool {
	return gain >= 0 && !math.IsNaN(gain) && !math.IsInf(gain, 0)
}
