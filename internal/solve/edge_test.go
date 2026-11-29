package solve

import (
	"shadetrack/internal/model"
	"testing"
)

func TestEmptyInput(t *testing.T) {
	res, warn := Run(model.MeasurementFile{Cameras: []string{"cam0"}}, model.DefaultConfig())
	if res == nil {
		t.Fatal("should return result even for empty input")
	}
	if len(warn) == 0 {
		t.Fatal("expected a warning for degenerate input")
	}
}
func TestSingleObservationNoCrash(t *testing.T) {
	in := model.MeasurementFile{Cameras: []string{"cam0", "cam1"}, Observations: []model.Observation{
		{Time: 0, Camera: "cam0", Kind: "gray", AnchorID: "c", R: 0.4, G: 0.4, B: 0.4, Std: 0.001, NPixels: 100},
		{Time: 0, Camera: "cam1", Kind: "gray", AnchorID: "c", R: 0.41, G: 0.41, B: 0.41, Std: 0.001, NPixels: 100},
	}}
	res, _ := Run(in, model.DefaultConfig())
	if len(res.Timeline) != 2 {
		t.Fatalf("expected 2 timeline nodes, got %d", len(res.Timeline))
	}
}
func TestZeroValueMeasurementNoNaN(t *testing.T) {
	in := model.MeasurementFile{Cameras: []string{"cam0", "cam1"}, Observations: []model.Observation{
		{Time: 0, Camera: "cam0", Kind: "gray", AnchorID: "c", R: 0, G: 0, B: 0, Std: 0, NPixels: 10},
		{Time: 0, Camera: "cam1", Kind: "gray", AnchorID: "c", R: 0.4, G: 0.4, B: 0.4, Std: 0.001, NPixels: 10},
		{Time: 1, Camera: "cam0", Kind: "gray", AnchorID: "c", R: 0.3, G: 0.3, B: 0.3, Std: 0.001, NPixels: 10},
		{Time: 1, Camera: "cam1", Kind: "gray", AnchorID: "c", R: 0.31, G: 0.31, B: 0.31, Std: 0.001, NPixels: 10},
	}}
	res, _ := Run(in, model.DefaultConfig())
	for _, n := range res.Timeline {
		for _, v := range []float64{n.GainLogR, n.GainLogG, n.GainLogB, n.AEStops} {
			if v != v {
				t.Fatal("NaN produced")
			}
		}
	}
}
