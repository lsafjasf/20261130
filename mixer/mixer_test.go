package mixer

import "testing"

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func assertRoute(t *testing.T, mix BusMix, id ChannelID, wantAudible bool) {
	t.Helper()
	route, ok := mix.Routes[id]
	if !ok {
		t.Fatalf("channel %q missing from %s mix", id, mix.Bus)
	}
	if route.Audible != wantAudible {
		t.Fatalf("channel %q on %s: audible=%v want %v (reason=%q)",
			id, mix.Bus, route.Audible, wantAudible, route.Reason)
	}
}

// TestDestructiveSoloNeverTouchesProgram is the core safety invariant: a
// monitor solo changes only the monitor bus and never the program output.
func TestDestructiveSoloNeverTouchesProgram(t *testing.T) {
	eng := NewEngine("voc", "gtr", "drums")

	before := eng.ProgramMix()
	if got := before.AudibleCount(); got != 3 {
		t.Fatalf("initial program audible count = %d, want 3", got)
	}

	must(t, eng.SetSolo("voc", true))

	mon := eng.MonitorMix()
	if !mon.SoloActive {
		t.Fatal("monitor should report an active solo")
	}
	assertRoute(t, mon, "voc", true)
	assertRoute(t, mon, "gtr", false)
	assertRoute(t, mon, "drums", false)

	prog := eng.ProgramMix()
	if prog.SoloActive {
		t.Fatal("program bus must never see solo state")
	}
	if prog.Talkback {
		t.Fatal("program bus must never carry talkback")
	}
	if got := prog.AudibleCount(); got != 3 {
		t.Fatalf("program changed under solo: audible=%d want 3", got)
	}
}

// TestOperatorLeavesDeskSoloRestored reproduces the reported incident: an
// automation override leaves a destructive solo engaged after the operator
// walks away. Popping the override frame restores the last manual state.
func TestOperatorLeavesDeskSoloRestored(t *testing.T) {
	eng := NewEngine("voc", "gtr", "drums")

	// Last human action: gtr muted, nothing soloed.
	must(t, eng.SetManualMute("gtr", true))

	// An automation/snapshot layer engages a solo on voc.
	eng.PushFrame("automation")
	must(t, eng.SetSolo("voc", true))
	if !eng.AnySoloActive() {
		t.Fatal("expected destructive solo while override is active")
	}

	// Emergency reset used when the desk is found abandoned.
	if removed := eng.ClearOverrides(); removed != 1 {
		t.Fatalf("ClearOverrides removed %d frames, want 1", removed)
	}

	if eng.AnySoloActive() {
		t.Fatal("solo must be cleared after overrides are removed")
	}
	mon := eng.MonitorMix()
	if mon.SoloActive {
		t.Fatal("monitor must not report solo after restore")
	}
	assertRoute(t, mon, "voc", true)
	assertRoute(t, mon, "gtr", false) // manual mute is remembered
	assertRoute(t, mon, "drums", true)

	// Program output is identical to the last manual state.
	prog := eng.ProgramMix()
	assertRoute(t, prog, "gtr", false)
	assertRoute(t, prog, "voc", true)
}

func TestNestedFramesRestoreLayerByLayer(t *testing.T) {
	eng := NewEngine("a", "b")

	eng.PushFrame("l1")
	must(t, eng.SetMute("a", true))

	eng.PushFrame("l2")
	must(t, eng.SetSolo("b", true))

	st, err := eng.EffectiveState("a")
	must(t, err)
	if !st.Mute || st.Solo || st.Channel != "a" {
		t.Fatalf("unexpected merged state: %+v", st)
	}
	bState, _ := eng.EffectiveState("b")
	if !bState.Solo {
		t.Fatalf("channel b should be soloed: %+v", bState)
	}

	// Pop l2: solo disappears, l1 mute remains.
	must(t, eng.PopFrame())
	if eng.AnySoloActive() {
		t.Fatal("solo from l2 should be gone after pop")
	}
	st, _ = eng.EffectiveState("a")
	if !st.Mute {
		t.Fatal("l1 mute must survive the l2 pop")
	}

	// Pop l1: back to pristine manual state.
	must(t, eng.PopFrame())
	st, _ = eng.EffectiveState("a")
	if st.Mute {
		t.Fatal("manual frame must be untouched by override mutes")
	}
}

func TestManualFrameCannotBePopped(t *testing.T) {
	eng := NewEngine("a")
	if err := eng.PopFrame(); err != ErrStackUnderflow {
		t.Fatalf("want ErrStackUnderflow, got %v", err)
	}
	if eng.Depth() != 1 {
		t.Fatalf("depth = %d, want 1", eng.Depth())
	}
}

func TestUnknownChannelRejected(t *testing.T) {
	eng := NewEngine("a")
	if err := eng.SetSolo("ghost", true); err != ErrUnknownChannel {
		t.Fatalf("want ErrUnknownChannel, got %v", err)
	}
	if _, err := eng.EffectiveState("ghost"); err != ErrUnknownChannel {
		t.Fatalf("want ErrUnknownChannel, got %v", err)
	}
}

func TestTopFrameWinsExplicitFalse(t *testing.T) {
	eng := NewEngine("a")
	must(t, eng.SetManualMute("a", true))

	eng.PushFrame("override")
	must(t, eng.SetMute("a", false)) // explicit false must override deeper true

	st, _ := eng.EffectiveState("a")
	if st.Mute {
		t.Fatal("top frame explicit false should win over deeper true")
	}
	must(t, eng.PopFrame())
	st, _ = eng.EffectiveState("a")
	if !st.Mute {
		t.Fatal("deeper manual mute must return after pop")
	}
}
