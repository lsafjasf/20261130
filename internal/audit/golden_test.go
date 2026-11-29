package audit

import (
	"encoding/json"
	"math"
	"os"
	"testing"
)

type goldenReport struct {
	Timing struct {
		PlateFPS        float64 `json:"plate_fps"`
		PlateShutterDeg float64 `json:"plate_shutter_deg"`
		CGFPS           float64 `json:"cg_fps"`
		ConformFPS      float64 `json:"conform_fps"`
		ConformShutter  float64 `json:"conform_shutter_deg"`
		TargetFPS       float64 `json:"target_fps"`
	} `json:"timing"`
	Frames []struct {
		Frame  int `json:"frame"`
		Kernel struct {
			Target struct {
				Start float64 `json:"start"`
				End   float64 `json:"end"`
			} `json:"target"`
			Samples []struct {
				Frame  int     `json:"frame"`
				Weight float64 `json:"weight"`
			} `json:"samples"`
			Coverage float64 `json:"coverage_fraction"`
		} `json:"kernel"`
		Occlusion struct {
			Pixels   int     `json:"pixels"`
			Fraction float64 `json:"fraction_of_frame"`
			Regions  []struct {
				Label  string `json:"label"`
				X      int    `json:"x"`
				Y      int    `json:"y"`
				Width  int    `json:"width"`
				Height int    `json:"height"`
				Pixels int    `json:"pixels"`
			} `json:"regions"`
		} `json:"occlusion"`
	} `json:"frames"`
}

func loadGolden(t *testing.T) goldenReport {
	t.Helper()
	raw, err := os.ReadFile("../../artifacts/example-report.json")
	if err != nil {
		t.Skipf("golden report not available: %v", err)
	}
	var g goldenReport
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatalf("decode golden: %v", err)
	}
	return g
}

func TestAllKernelsMatchGolden(t *testing.T) {
	g := loadGolden(t)
	c := TimingConfig{
		PlateFPS:        g.Timing.PlateFPS,
		PlateShutterDeg: g.Timing.PlateShutterDeg,
		CGFPS:           g.Timing.CGFPS,
		ConformFPS:      g.Timing.ConformFPS,
		ConformShutter:  g.Timing.ConformShutter,
		TargetFPS:       g.Timing.TargetFPS,
		FirstFrame:      g.Frames[0].Frame,
		FrameCount:      len(g.Frames),
	}
	exposure := ExposureSeconds(c.PlateFPS, c.PlateShutterDeg)

	if len(g.Frames) != 24 {
		t.Fatalf("golden frame count = %d, want 24", len(g.Frames))
	}
	for _, gf := range g.Frames {
		k := c.BuildKernel(gf.Frame, exposure, 135)
		if math.Abs(k.Start-gf.Kernel.Target.Start) > 1e-12 ||
			math.Abs(k.End-gf.Kernel.Target.End) > 1e-12 {
			t.Errorf("frame %d window [%.9f,%.9f], want [%.9f,%.9f]",
				gf.Frame, k.Start, k.End, gf.Kernel.Target.Start, gf.Kernel.Target.End)
		}
		if math.Abs(k.CoverageFraction-gf.Kernel.Coverage) > 1e-12 {
			t.Errorf("frame %d coverage %.12f, want %.12f",
				gf.Frame, k.CoverageFraction, gf.Kernel.Coverage)
		}
		if len(k.Samples) != len(gf.Kernel.Samples) {
			t.Fatalf("frame %d sample count %d, want %d",
				gf.Frame, len(k.Samples), len(gf.Kernel.Samples))
		}
		for i, gs := range gf.Kernel.Samples {
			if k.Samples[i].Frame != gs.Frame {
				t.Errorf("frame %d sample %d id %d, want %d",
					gf.Frame, i, k.Samples[i].Frame, gs.Frame)
			}
			if math.Abs(k.Samples[i].Weight-gs.Weight) > 1e-12 {
				t.Errorf("frame %d sample %d weight %.12f, want %.12f",
					gf.Frame, i, k.Samples[i].Weight, gs.Weight)
			}
		}
	}
}
