// Package verify compares an estimated drift timeline against synthetic
// ground truth. Because both are pinned to zero at t0, comparison is on the
// drift delta relative to each camera's first timestamp.
package verify

import (
	"fmt"
	"math"

	"shadetrack/internal/model"
	"shadetrack/internal/synth"
)

// Score summarizes estimation accuracy.
type Score struct {
	RMSEStops float64
	MaxStops  float64
	Count     int
}

func (s Score) String() string {
	return fmt.Sprintf("n=%d rmse=%.4f stops max=%.4f stops", s.Count, s.RMSEStops, s.MaxStops)
}

// Evaluate matches timeline rows to truth points by camera and nearest time.
func Evaluate(res *model.SolveResult, truth []synth.Truth) (ae, awbR, awbB Score) {
	base := map[string]synth.Truth{}
	for _, tr := range truth {
		if _, ok := base[tr.Camera]; !ok {
			base[tr.Camera] = tr
		}
	}
	add := func(s *Score, d float64) {
		s.Count++
		s.RMSEStops += d * d
		s.MaxStops = math.Max(s.MaxStops, math.Abs(d))
	}
	for _, node := range res.Timeline {
		tr := nearest(truth, node.Camera, node.Time)
		b := base[node.Camera]
		trueAE := (0.2126*(tr.LogR-b.LogR) + 0.7152*(tr.LogG-b.LogG) + 0.0722*(tr.LogB-b.LogB)) / math.Ln2
		trueR := ((tr.LogR - b.LogR) - (tr.LogG - b.LogG)) / math.Ln2
		trueB := ((tr.LogB - b.LogB) - (tr.LogG - b.LogG)) / math.Ln2
		add(&ae, node.AEStops-trueAE)
		add(&awbR, node.AWBRedX-trueR)
		add(&awbB, node.AWBBlueX-trueB)
	}
	finalize := func(s *Score) {
		if s.Count > 0 {
			s.RMSEStops = math.Sqrt(s.RMSEStops / float64(s.Count))
		}
	}
	finalize(&ae)
	finalize(&awbR)
	finalize(&awbB)
	return
}

func nearest(truth []synth.Truth, cam string, t float64) synth.Truth {
	best := synth.Truth{}
	bestDist := math.Inf(1)
	for _, tr := range truth {
		if tr.Camera != cam {
			continue
		}
		if d := math.Abs(tr.Time - t); d < bestDist {
			bestDist, best = d, tr
		}
	}
	return best
}
