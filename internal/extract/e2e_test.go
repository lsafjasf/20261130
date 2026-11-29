package extract

import (
	"path/filepath"
	"testing"

	"shadetrack/internal/color"
	"shadetrack/internal/model"
	"shadetrack/internal/solve"
)

// TestExtractThenSolve drives the full frame-to-drift path: annotated PNG
// frames are measured into observations, then fed straight into the solver.
func TestExtractThenSolve(t *testing.T) {
	dir := t.TempDir()
	cams := []string{"cam0", "cam1"}
	gray := color.RGB{R: 0.38, G: 0.38, B: 0.38}
	skin := color.RGB{R: 0.5, G: 0.33, B: 0.25}
	manifest := &Manifest{Cameras: cams}
	for ti, tv := range []float64{0, 500, 1000} {
		for ci, cam := range cams {
			name := filepath.Join(cam, frameName(ti))
			// Slight per-camera gain drift encoded into the frame.
			drift := 1 + 0.03*float64(ti)*float64(ci+1)/10
			g := color.RGB{R: gray.R * drift, G: gray.G * drift, B: gray.B * drift}
			if err := WritePNG(filepath.Join(dir, name), synthFrame(g, 32, 32)); err != nil {
				t.Fatal(err)
			}
			_ = skin
			manifest.Frames = append(manifest.Frames, FrameInput{
				Time: tv, Path: name, Space: "srgb",
				ROIs: []ROI{{
					Kind: "gray", AnchorID: "card1", Camera: cam,
					X0: 4, Y0: 4, X1: 28, Y1: 28,
				}},
			})
		}
	}
	meas, err := Run(manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(meas.Observations) != 6 {
		t.Fatalf("expected 6 gray observations, got %d", len(meas.Observations))
	}
	cfg := model.DefaultConfig()
	res, warnings := solve.Run(meas, cfg)
	if len(warnings) > 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if !res.Connected {
		t.Fatal("two cameras sharing a gray card must be connected")
	}
	// cam1 drifts more than cam0; final relative AE drift must be positive.
	var cam1End model.NodeState
	for _, n := range res.Timeline {
		if n.Camera == "cam1" && n.Time == 1000 {
			cam1End = n
		}
	}
	if cam1End.AEStops <= 0 {
		t.Fatalf("expected positive cam1 drift, got %.4f stops", cam1End.AEStops)
	}
}

func frameName(i int) string {
	return "frame" + string(rune('0'+i)) + ".png"
}
