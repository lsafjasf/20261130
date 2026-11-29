package mixer

import (
	"math"
	"testing"
)

// tagSource emits a constant, uniquely identifiable amplitude so tests can
// tell exactly which sources ended up in a mix. It is silent outside
// [startFrame, endFrame).
type tagSource struct {
	id         string
	prio       Priority
	tag        float64
	startFrame uint64
	endFrame   uint64 // exclusive; use math.MaxUint64 for "forever"
}

func (s *tagSource) ID() string         { return s.id }
func (s *tagSource) Priority() Priority { return s.prio }
func (s *tagSource) ReadFrame(index uint64, dst []float64) (ok bool) {
	if index < s.startFrame || index >= s.endFrame {
		return false
	}
	for i := range dst {
		dst[i] = s.tag
	}
	return true
}

// rampSource emits value = gain * absoluteSamplePosition, so any timeline
// drift (e.g. after a reconnect) shows up as a wrong sample value.
type rampSource struct {
	id   string
	prio Priority
	gain float64
}

func (s *rampSource) ID() string         { return s.id }
func (s *rampSource) Priority() Priority { return s.prio }
func (s *rampSource) ReadFrame(index uint64, dst []float64) (ok bool) {
	base := index * uint64(len(dst))
	for i := range dst {
		dst[i] = s.gain * float64(base+uint64(i))
	}
	return true
}

const tol = 1e-9

func assertFrame(t *testing.T, name string, got []float64, want float64) {
	t.Helper()
	for i, s := range got {
		if math.Abs(s-want) > tol {
			t.Fatalf("%s: sample %d = %v, want %v", name, i, s, want)
		}
	}
}

func newTestMixer(t *testing.T, frameSize int) *Mixer {
	t.Helper()
	m, err := New(frameSize, 0.25)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return m
}

// Each endpoint must hear every source except its own (mix-minus), so a
// remote guest never gets their own echo back.
func TestMixMinusPerEndpoint(t *testing.T) {
	m := newTestMixer(t, 4)
	host := &tagSource{id: "host", tag: 0.5, endFrame: math.MaxUint64}
	guest := &tagSource{id: "guest", tag: 0.8, endFrame: math.MaxUint64}
	for _, src := range []Source{host, guest} {
		if err := m.AddSource(src); err != nil {
			t.Fatalf("AddSource: %v", err)
		}
	}
	if err := m.AddEndpoint(Endpoint{ID: "host-mon", OwnSource: "host"}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEndpoint(Endpoint{ID: "guest-mon", OwnSource: "guest"}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEndpoint(Endpoint{ID: "program"}); err != nil { // hears all
		t.Fatal(err)
	}

	out := m.MixFrame()
	assertFrame(t, "host monitor hears guest only", out["host-mon"], 0.8)
	assertFrame(t, "guest monitor hears host only (no echo)", out["guest-mon"], 0.5)
	assertFrame(t, "program hears both", out["program"], 1.3)
}

// While an emergency prompt is active it must reach every monitor (including
// the local return) at full gain, and normal sources must duck.
func TestEmergencyPriorityAndDucking(t *testing.T) {
	m := newTestMixer(t, 4)
	if err := m.AddSource(&tagSource{id: "host", tag: 0.4, endFrame: math.MaxUint64}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddSource(&tagSource{id: "guest", tag: 0.4, endFrame: math.MaxUint64}); err != nil {
		t.Fatal(err)
	}
	// Emergency prompt only on frames 1..2.
	if err := m.AddSource(&tagSource{
		id: "alert", prio: PriorityEmergency, tag: 1.0,
		startFrame: 1, endFrame: 3,
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEndpoint(Endpoint{ID: "host-mon", OwnSource: "host"}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEndpoint(Endpoint{ID: "guest-mon", OwnSource: "guest"}); err != nil {
		t.Fatal(err)
	}

	// Frame 0: no alert, full level.
	out := m.MixFrame()
	assertFrame(t, "frame0 host-mon", out["host-mon"], 0.4)
	assertFrame(t, "frame0 guest-mon", out["guest-mon"], 0.4)

	// Frames 1-2: alert at full gain, normal source ducked to 0.25.
	for f := 1; f <= 2; f++ {
		out = m.MixFrame()
		want := 0.4*0.25 + 1.0
		assertFrame(t, "alert frame host-mon", out["host-mon"], want)
		assertFrame(t, "alert frame guest-mon", out["guest-mon"], want)
	}

	// Frame 3: alert over, levels restored.
	out = m.MixFrame()
	assertFrame(t, "frame3 host-mon", out["host-mon"], 0.4)
}

// A dropped source must contribute silence (not stale or misaligned audio),
// and after reconnect its samples must line up with the mixer timeline.
func TestDisconnectAndReconnectAlignment(t *testing.T) {
	const frameSize = 8
	m := newTestMixer(t, frameSize)
	guest := &rampSource{id: "guest", gain: 0.001}
	if err := m.AddSource(guest); err != nil {
		t.Fatal(err)
	}
	if err := m.AddEndpoint(Endpoint{ID: "host-mon", OwnSource: "host"}); err != nil {
		t.Fatal(err)
	}

	wantFrame := func(index uint64) []float64 {
		want := make([]float64, frameSize)
		base := index * frameSize
		for i := range want {
			want[i] = 0.001 * float64(base+uint64(i))
		}
		return want
	}
	assertRamp := func(name string, got, want []float64) {
		t.Helper()
		for i := range got {
			if math.Abs(got[i]-want[i]) > tol {
				t.Fatalf("%s: sample %d = %v, want %v", name, i, got[i], want[i])
			}
		}
	}

	// Frames 0-1: connected, ramp aligned to absolute sample position.
	for f := uint64(0); f < 2; f++ {
		assertRamp("connected", m.MixFrame()["host-mon"], wantFrame(f))
	}

	// Disconnect: frames 2-4 must be pure silence.
	if err := m.DisconnectSource("guest"); err != nil {
		t.Fatal(err)
	}
	for f := uint64(2); f < 5; f++ {
		assertFrame(t, "dropped frame is silent", m.MixFrame()["host-mon"], 0)
	}

	// Reconnect: audio resumes at the mixer's current position (frame 5),
	// not where the source left off.
	if err := m.ReconnectSource("guest"); err != nil {
		t.Fatal(err)
	}
	assertRamp("reconnected", m.MixFrame()["host-mon"], wantFrame(5))

	stats := m.Stats()["guest"]
	if !stats.Connected || stats.Reconnects != 1 || stats.DroppedFrames != 3 {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	if stats.FirstDropFrame != 2 {
		t.Fatalf("FirstDropFrame = %d, want 2", stats.FirstDropFrame)
	}
}

// Disconnecting an unknown source and duplicate registrations must error.
func TestRegistrationErrors(t *testing.T) {
	m := newTestMixer(t, 4)
	if err := m.DisconnectSource("nope"); err == nil {
		t.Fatal("expected error for unknown source")
	}
	if err := m.AddSource(&tagSource{id: "a", endFrame: 1}); err != nil {
		t.Fatal(err)
	}
	if err := m.AddSource(&tagSource{id: "a", endFrame: 1}); err == nil {
		t.Fatal("expected duplicate source error")
	}
	if err := m.AddEndpoint(Endpoint{}); err == nil {
		t.Fatal("expected empty endpoint ID error")
	}
	if _, err := New(0, 0.5); err == nil {
		t.Fatal("expected frameSize error")
	}
	if _, err := New(4, 1.5); err == nil {
		t.Fatal("expected duckGain error")
	}
}
