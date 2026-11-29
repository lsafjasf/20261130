package solve

import (
	"math"
	"testing"

	"shadetrack/internal/model"
)

// noiseFree builds a three-camera, four-timestep problem with known log-gain
// drift observed through all three anchor families.
func noiseFree() (model.MeasurementFile, map[string][][3]float64) {
	cams := []string{"cam0", "cam1", "cam2"}
	times := []float64{0, 100, 200, 300}
	// true drift per camera, four timesteps of R,G,B log gain.
	drift := map[string][][3]float64{
		"cam0": {
			{0, 0, 0},
			{0.02, 0.015, 0.03},
			{0.04, 0.03, 0.06},
			{0.06, 0.045, 0.09},
		},
		"cam1": {
			{0, 0, 0},
			{-0.01, -0.02, 0.01},
			{-0.02, -0.04, 0.02},
			{-0.03, -0.06, 0.03},
		},
		"cam2": {
			{0, 0, 0},
			{0.03, 0.02, -0.01},
			{0.06, 0.04, -0.02},
			{0.09, 0.06, -0.03},
		},
	}
	gain := func(cam string, t int) [3]float64 {
		d := drift[cam][t]
		return [3]float64{math.Exp(d[0]), math.Exp(d[1]), math.Exp(d[2])}
	}
	var obs []model.Observation
	add := func(t int, cam, kind, anchor string, base [3]float64, other string) {
		g := gain(cam, t)
		obs = append(obs, model.Observation{
			Time: times[t], Camera: cam, Kind: kind, AnchorID: anchor,
			R: base[0] * g[0], G: base[1] * g[1], B: base[2] * g[2],
			Std: 0.001, NPixels: 500, OtherCamera: other,
		})
	}
	gray := [3]float64{0.4, 0.4, 0.4}
	skin := [3]float64{0.5, 0.33, 0.25}
	patch := [3]float64{0.3, 0.45, 0.2}
	for t := range times {
		for _, cam := range cams {
			add(t, cam, "gray", "card1", gray, "")
			add(t, cam, "skin", "faceA", skin, "")
		}
		add(t, "cam0", "overlap", "e01", patch, "cam1")
		add(t, "cam1", "overlap", "e01", patch, "cam0")
		add(t, "cam1", "overlap", "e12", patch, "cam2")
		add(t, "cam2", "overlap", "e12", patch, "cam1")
	}
	in := model.MeasurementFile{Space: "linear", Cameras: cams, Observations: obs}
	return in, drift
}

func TestNoiseFreeRecovery(t *testing.T) {
	in, drift := noiseFree()
	res, warnings := Run(in, model.DefaultConfig())
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if !res.Connected {
		t.Fatal("camera graph should be connected")
	}
	maxErr := 0.0
	for _, node := range res.Timeline {
		ti := int(math.Round(node.Time / 100))
		want := drift[node.Camera][ti]
		got := [3]float64{node.GainLogR, node.GainLogG, node.GainLogB}
		for ch := 0; ch < 3; ch++ {
			if e := math.Abs(got[ch] - want[ch]); e > maxErr {
				maxErr = e
			}
		}
	}
	if maxErr > 2e-3 {
		t.Fatalf("noise-free drift recovery error too large: %.6f log units", maxErr)
	}
}

func TestBaselinePinnedAtZero(t *testing.T) {
	in, _ := noiseFree()
	res, _ := Run(in, model.DefaultConfig())
	for _, node := range res.Timeline {
		if node.Time != 0 {
			continue
		}
		if math.Abs(node.AEStops) > 1e-8 || math.Abs(node.AWBRedX) > 1e-8 || math.Abs(node.AWBBlueX) > 1e-8 {
			t.Fatalf("%s baseline not pinned: %+v", node.Camera, node)
		}
	}
}

func TestInverseCorrection(t *testing.T) {
	in, _ := noiseFree()
	res, _ := Run(in, model.DefaultConfig())
	for _, c := range res.Corrections {
		if c.Time != 300 {
			continue
		}
		var node model.NodeState
		for _, n := range res.Timeline {
			if n.Camera == c.Camera && n.Time == 300 {
				node = n
			}
		}
		pairs := [][2]float64{
			{c.MultR, node.GainLogR},
			{c.MultG, node.GainLogG},
			{c.MultB, node.GainLogB},
		}
		for _, p := range pairs {
			if e := math.Abs(p[0]*math.Exp(p[1]) - 1); e > 1e-9 {
				t.Fatalf("%s correction is not inverse of gain: %.6f", c.Camera, e)
			}
		}
	}
}
