package main

import "testing"

func litAt(t *testing.T, log []Snapshot, at int64) Snapshot {
	t.Helper()
	for _, snap := range log {
		if snap.At == at {
			return snap
		}
	}
	t.Fatalf("no snapshot at t=%d", at)
	return Snapshot{}
}

func TestCutLatencyKeepsOldCameraLit(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 300, Hold: 1000})
	sw.Cut(0, BusProgram, 2)
	log := sw.Run()

	// At t=0 the command is only issued: cam1 is still the program out.
	if got := litAt(t, log, 0).Buses[BusProgram]; got != 1 {
		t.Fatalf("PGM out at t=0 = %d, want 1", got)
	}
	// At t=300 the cut is effective.
	if got := litAt(t, log, 300).Buses[BusProgram]; got != 2 {
		t.Fatalf("PGM out at t=300 = %d, want 2", got)
	}
}

func TestRecordBusKeepsOldCameraRed(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 100, Hold: 1000})
	sw.Cut(0, BusProgram, 2)
	log := sw.Run()

	// Program moved to cam2, but REC is still on cam1: cam1 stays RED.
	snap := litAt(t, log, 100)
	if snap.Lit[1] != Red {
		t.Fatalf("cam1 tally = %v, want RED (record bus still on it)", snap.Lit[1])
	}
	if snap.Lit[2] != Red {
		t.Fatalf("cam2 tally = %v, want RED", snap.Lit[2])
	}
}

func TestCutbackReturnsToPreviousSource(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 100, Hold: 1000})
	sw.Cut(0, BusProgram, 2)
	sw.Cutback(500, BusProgram)
	log := sw.Run()

	if got := litAt(t, log, 600).Buses[BusProgram]; got != 1 {
		t.Fatalf("PGM after cutback = %d, want 1", got)
	}
}

func TestCutSupersededByNewerCut(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 300, Hold: 1000})
	sw.Cut(0, BusProgram, 2)   // would complete at 300
	sw.Cut(100, BusProgram, 3) // supersedes, completes at 400
	log := sw.Run()

	if got := litAt(t, log, 300).Buses[BusProgram]; got != 1 {
		t.Fatalf("PGM at t=300 = %d, want 1 (first cut superseded)", got)
	}
	if got := litAt(t, log, 400).Buses[BusProgram]; got != 3 {
		t.Fatalf("PGM at t=400 = %d, want 3", got)
	}
}

func TestLinkDownHoldsThenDrops(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 100, Hold: 1000})
	sw.Cut(0, BusProgram, 2)
	sw.Disconnect(50) // mid-transition
	log := sw.Run()

	// Hold: last known tally kept, pending transition canceled.
	hold := litAt(t, log, 50)
	if hold.Link != LinkHold || hold.Lit[1] != Red {
		t.Fatalf("hold state = %v lit=%v, want HOLD with cam1 RED", hold.Link, hold.Lit)
	}
	// Expired: everything dark.
	down := litAt(t, log, 1050)
	if down.Link != LinkDown || len(down.Lit) != 0 {
		t.Fatalf("down state = %v lit=%v, want DOWN with no lights", down.Link, down.Lit)
	}
}

func TestReconnectResyncs(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 100, Hold: 500})
	sw.Disconnect(0)
	sw.Reconnect(2000, [numBuses]int{3, 2, 4, 2})
	log := sw.Run()

	snap := litAt(t, log, 2000)
	if snap.Link != LinkUp {
		t.Fatalf("link = %v, want UP", snap.Link)
	}
	if snap.Buses[BusProgram] != 2 || snap.Buses[BusPreview] != 3 {
		t.Fatalf("buses = %v, want resynced state", snap.Buses)
	}
	if snap.Lit[2] != Red || snap.Lit[3] != Green || snap.Lit[4] != Yellow {
		t.Fatalf("lit = %v, want cam2 RED cam3 GREEN cam4 YELLOW", snap.Lit)
	}
}

func TestCutIgnoredWhileLinkDown(t *testing.T) {
	sw := NewSwitcher(Config{Cameras: 4, Latency: 100, Hold: 500})
	sw.Disconnect(0)
	sw.Cut(100, BusProgram, 2)
	log := sw.Run()

	if got := litAt(t, log, 100).Buses[BusProgram]; got != 1 {
		t.Fatalf("PGM = %d, want 1 (cut ignored while link down)", got)
	}
}
