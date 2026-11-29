// Package mixer implements a multi-endpoint audio mixer with per-source
// mix-minus routing, monitor priority (ducking), and disconnect/reconnect
// handling. All sources are pulled on a shared mixer timeline so sample
// positions stay aligned across endpoints.
package mixer

import (
	"fmt"
	"sync"
)

// Priority classifies a source for monitor mixing.
type Priority int

const (
	// PriorityNormal is regular program audio (mics, remote guests).
	PriorityNormal Priority = iota
	// PriorityEmergency is a high-priority prompt (e.g. 紧急提示) that is
	// always audible in every monitor mix and ducks normal sources.
	PriorityEmergency
)

// Source produces audio on the mixer's shared timeline. ReadFrame must fill
// dst with the source's samples for the given absolute frame index
// (frame index * frameSize = absolute sample position). It returns ok=false
// when the source has no audio for that frame.
type Source interface {
	ID() string
	Priority() Priority
	ReadFrame(index uint64, dst []float64) (ok bool)
}

// Endpoint describes one listener's monitor feed.
type Endpoint struct {
	ID string
	// OwnSource is excluded from this endpoint's mix (mix-minus) so the
	// listener never hears their own echo. Empty means hear everything.
	OwnSource string
}

// SourceStats reports connection health for one source.
type SourceStats struct {
	Connected      bool
	DroppedFrames  uint64
	Reconnects     uint64
	FirstDropFrame uint64 // index of first dropped frame; valid if DroppedFrames > 0
}

type sourceState struct {
	src       Source
	connected bool
	stats     SourceStats
}

// Mixer pulls frames from all sources and renders one mix per endpoint.
type Mixer struct {
	frameSize int
	duckGain  float64

	mu        sync.Mutex
	sources   map[string]*sourceState
	endpoints map[string]Endpoint
	frame     uint64
}

// New creates a Mixer. frameSize is the number of samples per frame;
// duckGain (0..1] is applied to normal sources while an emergency source
// is active.
func New(frameSize int, duckGain float64) (*Mixer, error) {
	if frameSize <= 0 {
		return nil, fmt.Errorf("mixer: frameSize must be positive, got %d", frameSize)
	}
	if duckGain <= 0 || duckGain > 1 {
		return nil, fmt.Errorf("mixer: duckGain must be in (0,1], got %v", duckGain)
	}
	return &Mixer{
		frameSize: frameSize,
		duckGain:  duckGain,
		sources:   make(map[string]*sourceState),
		endpoints: make(map[string]Endpoint),
	}, nil
}

// FrameSize returns the mixer's frame size in samples.
func (m *Mixer) FrameSize() int { return m.frameSize }

// FrameIndex returns the index of the next frame to be mixed.
func (m *Mixer) FrameIndex() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.frame
}
