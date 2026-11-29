package mixer

import (
	"sync"
	"testing"
)

func TestPFLIgnoresMute(t *testing.T) {
	eng := NewEngine("voc", "gtr")
	must(t, eng.SetMute("voc", true))
	must(t, eng.SetSoloMode("voc", PFL))
	must(t, eng.SetSolo("voc", true))

	mon := eng.MonitorMix()
	// PFL feeds the channel pre-fade/pre-mute, so it stays audible.
	assertRoute(t, mon, "voc", true)
	assertRoute(t, mon, "gtr", false)

	// And the program bus still treats voc as muted.
	assertRoute(t, eng.ProgramMix(), "voc", false)
}

func TestAFLHonorsMute(t *testing.T) {
	eng := NewEngine("voc", "gtr")
	must(t, eng.SetSoloMode("voc", AFL))
	must(t, eng.SetMute("voc", true))
	must(t, eng.SetSolo("voc", true))

	mon := eng.MonitorMix()
	if !mon.SoloActive {
		t.Fatal("solo should be active")
	}
	assertRoute(t, mon, "voc", false) // AFL of a muted channel is silent
	assertRoute(t, mon, "gtr", false)
	if mon.AudibleCount() != 0 {
		t.Fatalf("audible count = %d, want 0", mon.AudibleCount())
	}
}

func TestSoloSafeChannelRetained(t *testing.T) {
	eng := NewEngine("voc", "reverb", "gtr")
	must(t, eng.SetSoloSafe("reverb", true))
	must(t, eng.SetSolo("voc", true))

	mon := eng.MonitorMix()
	assertRoute(t, mon, "voc", true)
	assertRoute(t, mon, "reverb", true) // solo-safe stays in the monitor mix
	assertRoute(t, mon, "gtr", false)
}

func TestTalkbackNeverReachesProgram(t *testing.T) {
	eng := NewEngine("voc", "gtr")

	eng.PushFrame("talkback")
	eng.SetTalkback(true)
	if !eng.EffectiveTalkback() {
		t.Fatal("talkback should be effective while frame is active")
	}

	prog := eng.ProgramMix()
	if prog.Talkback {
		t.Fatal("talkback must never be routed to program")
	}
	if prog.AudibleCount() != 2 {
		t.Fatalf("program routing changed under talkback: %d", prog.AudibleCount())
	}

	mon := eng.MonitorMix()
	if !mon.Talkback {
		t.Fatal("monitor should indicate active talkback")
	}

	// Releasing the frame clears talkback.
	must(t, eng.PopFrame())
	if eng.EffectiveTalkback() {
		t.Fatal("talkback must clear when its frame pops")
	}
}

func TestManualStateSurvivesOverrideCycle(t *testing.T) {
	eng := NewEngine("voc", "gtr")
	must(t, eng.SetManualSolo("voc", true))
	must(t, eng.SetManualMute("gtr", true))

	eng.PushFrame("preview")
	must(t, eng.SetSolo("gtr", true))
	must(t, eng.SetMute("voc", true))

	manual, err := eng.ManualState("voc")
	must(t, err)
	if manual.Solo == nil || !*manual.Solo {
		t.Fatal("manual solo for voc must remain true")
	}

	must(t, eng.PopFrame())
	voc, _ := eng.EffectiveState("voc")
	gtr, _ := eng.EffectiveState("gtr")
	if !voc.Solo || voc.Mute {
		t.Fatalf("voc not restored: %+v", voc)
	}
	if gtr.Solo || !gtr.Mute {
		t.Fatalf("gtr not restored: %+v", gtr)
	}
}

func TestSnapshotConsistency(t *testing.T) {
	eng := NewEngine("a", "b")
	eng.PushFrame("x")
	must(t, eng.SetSolo("a", true))

	snap := eng.Snapshot()
	if snap.Depth != 2 || len(snap.FrameNames) != 2 {
		t.Fatalf("unexpected snapshot depth: %+v", snap)
	}
	if !snap.Channels["a"].Solo || snap.Channels["b"].Solo {
		t.Fatalf("unexpected channel snapshot: %+v", snap.Channels)
	}
}

func TestConcurrentAccess(t *testing.T) {
	eng := NewEngine("a", "b", "c")
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(4)
		go func() { defer wg.Done(); _ = eng.SetSolo("a", true) }()
		go func() { defer wg.Done(); _ = eng.PopFrame() }()
		go func() { defer wg.Done(); _ = eng.ProgramMix() }()
		go func() {
			defer wg.Done()
			eng.PushFrame("race")
			_ = eng.SetMute("b", true)
			_ = eng.MonitorMix()
		}()
	}
	wg.Wait()
	// Final state must still be evaluable without panicking.
	_ = eng.ClearOverrides()
	if eng.Depth() != 1 {
		t.Fatalf("depth after cleanup = %d, want 1", eng.Depth())
	}
}
