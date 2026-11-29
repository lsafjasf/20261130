package pipeline

import (
	"math"
	"testing"
)

func testConfig() Config {
	return Config{
		Tiles: 4, Frames: 250, FrameRate: 25,
		SyncBufDepth: 2, TileService: 1.0, DisplayQueue: 1, Seed: 1,
	}
}

func TestEstimateAlignmentRecoversClock(t *testing.T) {
	clk := Clock{Offset: 0.0123, DriftPPM: 15}
	var pairs [][2]float64
	for i := 0; i < 100; i++ {
		tRef := float64(i) * 0.04
		pairs = append(pairs, [2]float64{clk.ToLocal(tRef), tRef})
	}
	a := EstimateAlignment(pairs)
	if math.Abs(a.Offset-clk.Offset) > 1e-9 {
		t.Fatalf("offset: got %v want %v", a.Offset, clk.Offset)
	}
	if math.Abs(a.DriftPPM-clk.DriftPPM) > 1e-6 {
		t.Fatalf("drift: got %v want %v", a.DriftPPM, clk.DriftPPM)
	}
}

func TestRunIsDeterministic(t *testing.T) {
	a := NewSim(testConfig()).Run()
	b := NewSim(testConfig()).Run()
	if len(a) != len(b) {
		t.Fatalf("frame count differs: %d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i].Stamps != b[i].Stamps || a[i].Late != b[i].Late {
			t.Fatalf("frame %d differs between runs", i)
		}
	}
}

func TestClockAlignmentAccuracy(t *testing.T) {
	cfg := testConfig()
	sim := NewSim(cfg)
	frames := sim.Run()
	aligns := AlignFrames(frames, cfg.Tiles, float64(cfg.SyncBufDepth)/cfg.FrameRate)
	for tile, clk := range sim.SyncClocks() {
		errMs := math.Abs(aligns[tile].Offset-clk.Offset) * 1e3
		if errMs > 1.0 {
			t.Fatalf("tile %d: alignment error %.3f ms exceeds 1 ms", tile, errMs)
		}
	}
}

func TestAnalyzeAttributesBackpressureToTileQueue(t *testing.T) {
	cfg := testConfig()
	sim := NewSim(cfg)
	frames := sim.Run()
	reports := Analyze(frames, cfg)

	slow, healthy := -1, -1
	for tile, rate := range sim.ServiceRates() {
		if rate < 1.0 {
			slow = tile
		} else if healthy < 0 {
			healthy = tile
		}
	}
	if slow < 0 {
		t.Fatal("seed 1 should produce at least one under-provisioned tile")
	}
	if reports[slow].Blame != "tile_in->tile_out" {
		t.Fatalf("slow tile %d: blame = %q, want tile_in->tile_out",
			slow, reports[slow].Blame)
	}
	if reports[slow].LateFrames == 0 {
		t.Fatalf("slow tile %d: expected late frames", slow)
	}
	if reports[healthy].LateFrames != 0 {
		t.Fatalf("healthy tile %d: got %d late frames, want 0",
			healthy, reports[healthy].LateFrames)
	}
}
