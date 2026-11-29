package calibrate

import (
	"math"
	"testing"

	"horizoncal/internal/model"
)

func TestRunSeparatesSlowDriftFromFastMotion(t *testing.T) {
	const n = 900
	mapped := make([]model.MappedFrame, n)
	start := int64(100_000_000_000)
	for i := 0; i < n; i++ {
		tns := start + int64(i)*33_333_333
		ts := float64(tns-start) / 1e9
		motion := 1.4*math.Sin(2*math.Pi*0.9*ts) +
			0.35*math.Sin(2*math.Pi*0.55*ts+0.8)
		drift := 0.45*math.Sin(2*math.Pi*0.045*ts) + 0.012*ts
		mapped[i] = model.MappedFrame{
			Frame: model.Frame{Index: i + 1, PTSNS: tns, ScanoutNS: tns,
				HorizonDeg: motion + drift},
			ScanoutIMUNS: tns,
			IMURollDeg:   motion,
			Valid:        true,
		}
	}

	r, err := Run(mapped, Options{DriftWindowNS: 2_000_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if r.PreError.RMSE < 0.15 {
		t.Fatalf("synthetic pre-error too small: %v", r.PreError.RMSE)
	}
	if r.PostError.RMSE > r.PreError.RMSE*0.1 {
		t.Fatalf("calibration did not remove drift: %.4f -> %.4f",
			r.PreError.RMSE, r.PostError.RMSE)
	}
	if r.ImprovementPct < 90 {
		t.Fatalf("improvement too small: %v", r.ImprovementPct)
	}
	if r.RealMotion.PeakToPeakDeg < 2.5 {
		t.Fatalf("fast motion was removed: %+v", r.RealMotion)
	}
	if r.DominantMotion != "real_motion" {
		t.Fatalf("unexpected dominant motion: %s", r.DominantMotion)
	}
}
