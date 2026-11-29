package fxsend

import (
	"math"
	"testing"
)

func allFinite(buf []float32) bool {
	for _, v := range buf {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return true
}

// TestEffectReceivesWetStream proves the effect is fed the exact wet
// buffer the send produces, including across a routing change.
func TestEffectReceivesWetStream(t *testing.T) {
	const n = 3000
	tl := Timeline{
		Fader: []GainPoint{{0, 0.3}},
		Send:  []GainPoint{{0, 0.9}},
		Mode:  []ModePoint{{1500, PostFader}},
	}
	cfg := DefaultReverbConfig(testSR)

	send := NewSend(tl, Config{
		InitialMode: PreFader, InitialFader: 0.3, InitialSend: 0.9,
		MigrationFrames: 800, Effect: NewReverb(cfg),
	})
	dry := constant(n, 0.6)
	wet := make([]float32, n)
	effectOut := make([]float32, n)
	send.Process(dry, wet, effectOut)

	reference := NewReverb(cfg)
	for i := 0; i < n; i++ {
		if got := reference.Process(wet[i]); math.Abs(float64(got-effectOut[i])) > 1e-6 {
			t.Fatalf("frame %d effect input diverged: %v vs %v", i, effectOut[i], got)
		}
	}
}

// TestReverbTailNoSuddenChange reproduces the reported failure: moving from
// post-fader (quiet tap) to pre-fader (loud tap) must not dump a level step
// into the reverb. A hard switch produces a large output discontinuity and
// prolongs the tail; the continuous migration keeps the same change smooth.
func TestReverbTailNoSuddenChange(t *testing.T) {
	const (
		n       = 6000
		eventAt = int64(2000)
		migrate = int64(500)
		fader   = float32(0.25)
	)
	tl := Timeline{
		Fader: []GainPoint{{0, fader}},
		Send:  []GainPoint{{0, 1}},
		Mode:  []ModePoint{{eventAt, PreFader}},
	}
	dry := constant(n, 1)

	smoothRev := NewReverb(DefaultReverbConfig(testSR))
	hardRev := NewReverb(DefaultReverbConfig(testSR))

	smooth := NewSend(tl, Config{
		InitialMode: PostFader, InitialFader: fader, InitialSend: 1,
		MigrationFrames: migrate, Effect: smoothRev,
	})
	hard := &hardSwitchSend{
		tl: tl, mode: PostFader, initialFader: fader, initialSend: 1,
	}

	smoothWet := make([]float32, n)
	hardWet := make([]float32, n)
	smoothOut := make([]float32, n)
	hardOut := make([]float32, n)

	smooth.Process(dry, smoothWet, smoothOut)
	hard.process(dry, hardWet)
	for i := range hardWet {
		hardOut[i] = hardRev.Process(hardWet[i])
	}

	if !allFinite(smoothOut) || !allFinite(hardOut) {
		t.Fatal("reverb output contains non-finite samples")
	}

	// Window around and after the switch. It extends past the comb delay
	// lines because the feedback structure does not surface an input step
	// until the first delayed sample returns.
	lo, hi := int(eventAt)-100, int(eventAt)+2500

	// The signal actually delivered to the effect: hard switching injects a
	// full-size one-sample step, the migration spreads it over migrate frames.
	hardWetStep := maxFirstDiff(hardWet[lo:hi])
	if hardWetStep < 0.5 {
		t.Fatalf("hard wet step = %v, want a full level discontinuity", hardWetStep)
	}
	smoothWetStep := maxFirstDiff(smoothWet[lo:hi])
	if smoothWetStep >= hardWetStep/100 {
		t.Fatalf("migration wet step %v is not far below hard switch %v", smoothWetStep, hardWetStep)
	}

	smoothStep := maxFirstDiff(smoothOut[lo:hi])
	hardStep := maxFirstDiff(hardOut[lo:hi])

	if hardStep < smoothWetStep {
		t.Fatalf("hard-switch reverb step = %v, want it to exceed the smooth input slope %v", hardStep, smoothWetStep)
	}
	// The parallel combs spread energy over time, so compare the largest
	// output slope rather than expect a full-size click. The hard switch's
	// returning comb tap still produces a clearly larger peak.
	if smoothStep >= hardStep/3 {
		t.Fatalf("migration reverb step %v is not far below hard switch %v", smoothStep, hardStep)
	}

	// The effect keeps its tail state; the stored energy must survive the
	// routing change instead of being cleared or reset.
	if e := smoothRev.Energy(); e <= 0 {
		t.Fatalf("reverb energy after switch = %v, want stored tail energy", e)
	}

	// Once migration completes, the wet level must reach the pre-fader tap,
	// proving this is a real routing move rather than a relabeled fixed path.
	if got := smoothWet[n-1]; math.Abs(float64(got-1)) > 1e-6 {
		t.Fatalf("final wet level = %v, want pre-fader level 1", got)
	}
}
