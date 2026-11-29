package fxsend

import (
	"math"
	"testing"
)

const testSR = 48000

func constant(n int, v float32) []float32 {
	buf := make([]float32, n)
	for i := range buf {
		buf[i] = v
	}

	return buf
}

// hardSwitchSend is the buggy reference: the tap flips in one sample and
// the send level steps, injecting a discontinuity into the effect input.
type hardSwitchSend struct {
	tl           Timeline
	mode         SendMode
	frame        int64
	initialFader float32
	initialSend  float32
}

func (h *hardSwitchSend) process(dry, wet []float32) {
	for i := range dry {
		mode, changed, next := modeAt(h.tl.Mode, h.frame, h.mode)
		if changed {
			mode = next
		}
		h.mode = mode
		faderGain := valueAt(h.tl.Fader, h.frame, h.initialFader)
		sendGain := valueAt(h.tl.Send, h.frame, h.initialSend)
		tap := dry[i]
		if h.mode == PostFader {
			tap = dry[i] * faderGain
		}
		wet[i] = tap * sendGain
		h.frame++
	}
}

func maxFirstDiff(buf []float32) float32 {
	var m float32
	for i := 1; i < len(buf); i++ {
		if d := float32(math.Abs(float64(buf[i] - buf[i-1]))); d > m {
			m = d
		}
	}
	return m
}

func TestWetStreamIsContinuousAcrossSwitch(t *testing.T) {
	const (
		n       = 4000
		eventAt = int64(2000)
		migrate = int64(1000)
		fader   = float32(0.25)
	)
	dry := constant(n, 1)
	tl := Timeline{
		Fader: []GainPoint{{0, fader}},
		Send:  []GainPoint{{0, 1}},
		Mode:  []ModePoint{{eventAt, PostFader}},
	}

	smooth := NewSend(tl, Config{
		InitialMode:     PreFader,
		InitialFader:    fader,
		InitialSend:     1,
		MigrationFrames: migrate,
	})
	hard := &hardSwitchSend{tl: tl, mode: PreFader, initialFader: fader, initialSend: 1}

	smoothWet := make([]float32, n)
	hardWet := make([]float32, n)
	smoothOut := make([]float32, n)
	smooth.Process(dry, smoothWet, smoothOut)
	hard.process(dry, hardWet)

	// The hard switch steps by nearly the full fader attenuation.
	hardJump := maxFirstDiff(hardWet)
	if hardJump < 0.5 {
		t.Fatalf("hard-switch reference jump = %v, want > 0.5", hardJump)
	}

	// The smooth migration spreads that same distance over migrate frames.
	wantSlope := (1 - fader) / float32(migrate)
	gotSlope := maxFirstDiff(smoothWet)
	if gotSlope > wantSlope*1.01 {
		t.Fatalf("smooth per-sample step = %v, want <= %v", gotSlope, wantSlope)
	}
	if gotSlope >= hardJump/100 {
		t.Fatalf("migration not smoother than hard switch: %v vs %v", gotSlope, hardJump)
	}

	// Endpoints must match the physical taps for the respective modes.
	if math.Abs(float64(smoothWet[0]-1)) > 1e-6 {
		t.Fatalf("pre-fader wet = %v, want 1", smoothWet[0])
	}
	if math.Abs(float64(smoothWet[n-1]-fader)) > 1e-6 {
		t.Fatalf("post-fader wet = %v, want %v", smoothWet[n-1], fader)
	}
}

func TestWeightMigratesOverConfiguredFrames(t *testing.T) {
	const (
		eventAt = int64(100)
		migrate = int64(10)
	)
	tl := Timeline{Mode: []ModePoint{{eventAt, PostFader}}}
	s := NewSend(tl, Config{InitialMode: PreFader, MigrationFrames: migrate})

	dry := constant(130, 1)
	wet := make([]float32, 130)
	out := make([]float32, 130)
	s.Process(dry[:eventAt], wet[:eventAt], out[:eventAt])
	if w := s.PreWeight(); w != 1 {
		t.Fatalf("weight before event = %v, want 1", w)
	}

	// First event frame performs the first ramp step, not an instant flip.
	s.Process(dry[eventAt:eventAt+1], wet[eventAt:eventAt+1], out[eventAt:eventAt+1])
	if w := s.PreWeight(); math.Abs(float64(w-0.9)) > 1e-6 {
		t.Fatalf("weight after first migration frame = %v, want 0.9", w)
	}

	s.Process(dry[eventAt+1:], wet[eventAt+1:], out[eventAt+1:])
	if w := s.PreWeight(); w != 0 {
		t.Fatalf("weight after migration = %v, want 0", w)
	}
}

func TestSteadyStateRouting(t *testing.T) {
	dry := constant(64, 0.8)
	fader, send := float32(0.4), float32(0.7)

	pre := NewSend(Timeline{}, Config{
		InitialMode: PreFader, InitialFader: fader, InitialSend: send,
	})
	wet := make([]float32, 64)
	out := make([]float32, 64)
	pre.Process(dry, wet, out)
	wantPre := 0.8 * send
	for i, v := range wet {
		if math.Abs(float64(v-wantPre)) > 1e-6 {
			t.Fatalf("pre wet[%d] = %v, want %v (fader must be ignored)", i, v, wantPre)
		}
	}

	post := NewSend(Timeline{}, Config{
		InitialMode: PostFader, InitialFader: fader, InitialSend: send,
	})
	post.Process(dry, wet, out)
	wantPost := 0.8 * fader * send
	for i, v := range wet {
		if math.Abs(float64(v-wantPost)) > 1e-6 {
			t.Fatalf("post wet[%d] = %v, want %v", i, v, wantPost)
		}
	}
}

func TestAutomationIsSampleAccurate(t *testing.T) {
	tl := Timeline{
		Fader: []GainPoint{{0, 0.5}, {100, 0.5}},
		Send:  []GainPoint{{0, 0}, {100, 1}},
	}
	s := NewSend(tl, Config{InitialMode: PreFader, MigrationFrames: 1})
	dry := constant(101, 1)
	wet := make([]float32, 101)
	out := make([]float32, 101)
	s.Process(dry, wet, out)
	// Pre-fader ignores the fader; wet is the linearly interpolated send gain.
	if got := wet[50]; math.Abs(float64(got-0.5)) > 1e-6 {
		t.Fatalf("interpolated wet at frame 50 = %v, want 0.5", got)
	}
	if got := wet[100]; math.Abs(float64(got-1)) > 1e-6 {
		t.Fatalf("wet at final breakpoint = %v, want 1", got)
	}
}

func TestStackedModeEventsStayBounded(t *testing.T) {
	const (
		n       = 4000
		migrate = int64(2000)
		fader   = float32(0.1)
	)
	tl := Timeline{
		Fader: []GainPoint{{0, fader}},
		Send:  []GainPoint{{0, 1}},
		Mode: []ModePoint{
			{1000, PostFader},
			{1500, PreFader},
			{2500, PostFader},
		},
	}
	s := NewSend(tl, Config{
		InitialMode: PreFader, InitialFader: fader, InitialSend: 1,
		MigrationFrames: migrate,
	})
	dry := constant(n, 1)
	wet := make([]float32, n)
	out := make([]float32, n)
	s.Process(dry, wet, out)

	slopeBound := (1-fader)/float32(migrate) + 1e-6
	for i := 1; i < n; i++ {
		if d := float32(math.Abs(float64(wet[i] - wet[i-1]))); d > slopeBound {
			t.Fatalf("frame %d step %v exceeds bound %v", i, d, slopeBound)
		}
		if wet[i] < fader-1e-6 || wet[i] > 1+1e-6 {
			t.Fatalf("frame %d wet %v outside tap range", i, wet[i])
		}
	}
}
