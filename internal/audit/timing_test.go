package audit

import (
	"math"
	"testing"
)

func testConfig() TimingConfig {
	return TimingConfig{
		PlateFPS:        48,
		PlateShutterDeg: 270,
		CGFPS:           480,
		ConformFPS:      24,
		ConformShutter:  180,
		TargetFPS:       24,
		FirstFrame:      1001,
		FrameCount:      24,
	}
}

func approx(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.15f, want %.15f", name, got, want)
	}
}

func TestExposureAndRequiredShutter(t *testing.T) {
	c := testConfig()
	s := c.Summarize()
	approx(t, "plate exposure", s.PlateExposureSec, 0.015625, 1e-12)
	approx(t, "conform exposure", s.ConformExposureSec, 0.020833333333333332, 1e-12)
	approx(t, "required shutter", s.RequiredShutterDeg, 135, 1e-9)
	approx(t, "overshutter", s.OvershutterFactor, 4.0/3.0, 1e-12)
	if !s.PhysicalMismatch {
		t.Fatal("expected physical mismatch flag")
	}
}

func TestFrame1001Kernel(t *testing.T) {
	c := testConfig()
	exposure := ExposureSeconds(c.PlateFPS, c.PlateShutterDeg)
	k := c.BuildKernel(1001, exposure, 135)

	approx(t, "window start", k.Start, 0.013020833333333332, 1e-15)
	approx(t, "window end", k.End, 0.028645833333333332, 1e-15)
	approx(t, "coverage", k.CoverageFraction, 1.0, 1e-12)

	wantFrames := []int{7, 8, 9, 10, 11, 12, 13, 14}
	if len(k.Samples) != len(wantFrames) {
		t.Fatalf("sample count = %d, want %d", len(k.Samples), len(wantFrames))
	}
	wantWeights := []float64{0.1, 2.0 / 15, 2.0 / 15, 2.0 / 15, 2.0 / 15, 2.0 / 15, 2.0 / 15, 0.1}
	sum := 0.0
	for i, s := range k.Samples {
		if s.Frame != wantFrames[i] {
			t.Errorf("sample %d frame = %d, want %d", i, s.Frame, wantFrames[i])
		}
		approx(t, "weight", s.Weight, wantWeights[i], 1e-12)
		sum += s.Weight
	}
	approx(t, "weight sum", sum, 1.0, 1e-12)

	// First sample center and its 3/4-bin overlap.
	approx(t, "first center", k.Samples[0].CenterSeconds, 0.013541666666666667, 1e-15)
	approx(t, "first overlap", k.Samples[0].OverlapSeconds, 0.0015625, 1e-15)
}

func TestFrame1002Window(t *testing.T) {
	c := testConfig()
	exposure := ExposureSeconds(c.PlateFPS, c.PlateShutterDeg)
	k := c.BuildKernel(1002, exposure, 135)
	approx(t, "window start", k.Start, 0.0546875, 1e-15)
	approx(t, "window end", k.End, 0.0703125, 1e-15)
	if k.Samples[0].Frame != 27 || k.Samples[len(k.Samples)-1].Frame != 34 {
		t.Fatalf("frame range = %d..%d, want 27..34", k.Samples[0].Frame, k.Samples[len(k.Samples)-1].Frame)
	}
}

func TestLastFrame(t *testing.T) {
	c := testConfig()
	exposure := ExposureSeconds(c.PlateFPS, c.PlateShutterDeg)
	k := c.BuildKernel(1024, exposure, 135)
	approx(t, "window start", k.Start, 0.9713541666666666, 1e-12)
	approx(t, "window end", k.End, 0.9869791666666666, 1e-12)
	if k.Samples[0].Frame != 467 || k.Samples[len(k.Samples)-1].Frame != 474 {
		t.Fatalf("frame range = %d..%d, want 467..474", k.Samples[0].Frame, k.Samples[len(k.Samples)-1].Frame)
	}
}
