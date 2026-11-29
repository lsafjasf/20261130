package verify

import (
	"math/rand"
	"testing"

	"shadetrack/internal/model"
	"shadetrack/internal/solve"
	"shadetrack/internal/synth"
)

func TestEvaluateSynthetic(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	ds := synth.Generate(rng, 18, 1800, true)
	res, warnings := solve.Run(ds.Measurements, model.DefaultConfig())
	if len(warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	ae, awbR, awbB := Evaluate(res, ds.Truth)
	// Noisy synthetic data with injected outliers: keep a generous ceiling.
	if ae.RMSEStops > 0.15 || ae.MaxStops > 0.5 {
		t.Fatalf("AE accuracy regressed: %s", ae)
	}
	if awbR.RMSEStops > 0.15 || awbB.RMSEStops > 0.15 {
		t.Fatalf("AWB accuracy regressed: %s / %s", awbR, awbB)
	}
}

func TestEvaluatePreservesBaseline(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	ds := synth.Generate(rng, 12, 1200, false)
	res, _ := solve.Run(ds.Measurements, model.DefaultConfig())
	for _, node := range res.Timeline {
		if node.Time != 0 {
			continue
		}
		const eps = 1e-3
		if absF(node.AEStops) > eps || absF(node.AWBRedX) > eps || absF(node.AWBBlueX) > eps {
			t.Fatalf("%s baseline drift must be exactly zero: %+v", node.Camera, node)
		}
	}
}

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
