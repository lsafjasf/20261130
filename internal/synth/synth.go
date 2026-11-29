// Package synth generates a realistic four-camera interview dataset with
// known ground-truth drift, used to validate the estimation pipeline.
package synth

import (
	"math"
	"math/rand"

	colorkit "shadetrack/internal/color"
	"shadetrack/internal/model"
)

// Truth is one camera's true log-gain drift at one timestamp.
type Truth struct {
	Time   float64
	Camera string
	LogR   float64
	LogG   float64
	LogB   float64
}

// Dataset bundles generated measurements with their ground truth.
type Dataset struct {
	Measurements model.MeasurementFile
	Truth        []Truth
	Times        []float64
}

// Generate builds the synthetic interview.
//
// Cameras share slowly changing scene light (unobservable common mode) plus
// individual AE/AWB drift ramps and mild oscillation. Each camera keeps its
// own static creative exposure offset, which must survive correction.
func Generate(rng *rand.Rand, nTimes int, durationS float64, withGaps bool) Dataset {
	cams := []string{"cam0", "cam1", "cam2", "cam3"}
	times := make([]float64, nTimes)
	for i := 0; i < nTimes; i++ {
		times[i] = durationS * float64(i) / float64(nTimes-1)
	}

	// Static creative offsets per camera (never drift, preserved by design).
	creative := []struct{ r, g, b float64 }{
		{0.00, 0.00, 0.00},
		{0.12, 0.10, 0.08},
		{-0.07, -0.05, -0.03},
		{0.05, 0.02, -0.04},
	}
	// Individual drift slopes in log units over the full duration.
	slope := []struct{ r, g, b float64 }{
		{0.18, 0.15, 0.22},
		{-0.10, -0.08, -0.04},
		{0.06, 0.02, -0.12},
		{-0.16, -0.12, -0.20},
	}

	truthAt := func(camIdx int, t float64) (float64, float64, float64) {
		u := t / durationS
		s := slope[camIdx]
		// common scene-light ramp, identical for all cameras
		common := 0.05 * u
		wave := 0.015 * math.Sin(2*math.Pi*u*1.3+float64(camIdx))
		c := creative[camIdx]
		return c.r + s.r*u + common + wave,
			c.g + s.g*u + common + wave,
			c.b + s.b*u + common + wave
	}

	var truth []Truth
	for ci, cam := range cams {
		for _, t := range times {
			lr, lg, lb := truthAt(ci, t)
			truth = append(truth, Truth{t, cam, lr, lg, lb})
		}
	}

	obs := func(t float64, ci int, kind, anchor string, base colorkit.RGB, noise float64, other string) model.Observation {
		lr, lg, lb := truthAt(ci, t)
		mul := colorkit.RGB{R: math.Exp(lr), G: math.Exp(lg), B: math.Exp(lb)}
		sample := colorkit.RGB{
			R: base.R * mul.R * (1 + rng.NormFloat64()*noise),
			G: base.G * mul.G * (1 + rng.NormFloat64()*noise),
			B: base.B * mul.B * (1 + rng.NormFloat64()*noise),
		}
		return model.Observation{
			Time: t, Camera: cams[ci], Kind: kind, AnchorID: anchor,
			R: sample.R, G: sample.G, B: sample.B,
			Std: noise * (base.R + base.G + base.B) / 3, NPixels: 400, OtherCamera: other,
		}
	}

	grayBase := colorkit.RGB{R: 0.42, G: 0.42, B: 0.42}
	skinBase := colorkit.RGB{R: 0.52, G: 0.34, B: 0.26}
	overlapBase := colorkit.RGB{R: 0.30, G: 0.45, B: 0.20}

	var measurements []model.Observation
	for ti, t := range times {
		// Gray card: all four cameras at early times, only a rotating subset
		// later, mimicking a card shown periodically.
		for ci := range cams {
			if withGaps && ti > 2 && (ti+ci)%3 != 0 {
				continue
			}
			measurements = append(measurements, obs(t, ci, "gray", "card1", grayBase, 0.012, ""))
		}
		// Skin: one shared face seen by cameras 0..2; cam3 sees it late.
		for ci := 0; ci < 4; ci++ {
			if withGaps && ci == 3 && ti < 3 {
				continue
			}
			measurements = append(measurements, obs(t, ci, "skin", "faceA", skinBase, 0.02, ""))
		}
		// Overlaps: a chain 0-1, 1-2, 2-3 so the graph stays connected even
		// when gray-card coverage thins out.
		for edge := 0; edge < 3; edge++ {
			if withGaps && ti > 4 && (ti+edge)%2 == 1 {
				continue
			}
			a, b := edge, edge+1
			measurements = append(measurements, obs(t, a, "overlap",
				"edge"+string(rune('0'+edge)), overlapBase, 0.025, cams[b]))
			measurements = append(measurements, obs(t, b, "overlap",
				"edge"+string(rune('0'+edge)), overlapBase, 0.025, cams[a]))
		}
	}

	// A handful of gross outliers to exercise Huber robustness.
	for k := 0; k < 6; k++ {
		idx := rng.Intn(len(measurements))
		o := measurements[idx]
		o.R *= 1.35
		o.B *= 0.72
		measurements[idx] = o
	}

	return Dataset{
		Measurements: model.MeasurementFile{Space: "linear", Cameras: cams, Observations: measurements},
		Truth:        truth,
		Times:        times,
	}
}
