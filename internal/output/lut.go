// Package output renders solver results into production artifacts:
// correction curves, 1D LUTs, drift timeline and an HTML report.
package output

import (
	"fmt"
	"io"
	"math"

	"shadetrack/internal/color"
	"shadetrack/internal/model"
)

// knee applies a soft highlight rolloff in linear light. softness 0 gives a
// hard clip at kneeStart; larger values compress smoothly toward 1.
func knee(v, kneeStart, softness float64) float64 {
	if v <= kneeStart {
		return v
	}
	if softness <= 1e-6 {
		return math.Min(v, kneeStart)
	}
	span := 1 - kneeStart
	t := (v - kneeStart) / span
	// saturating curve: f(0)=0, f'(0)=1, f→1
	f := softness * t / (1 + softness*t)
	return kneeStart + span*f
}

// WriteCube writes a 1D per-channel .cube LUT for one correction keyframe.
// Domain is sRGB 0..1 on both sides, matching typical grading pipelines.
func WriteCube(w io.Writer, c model.Correction, size int) error {
	if size < 2 {
		size = 65
	}
	if _, err := fmt.Fprintf(w, "TITLE \"shadetrack %s t=%.2f\"\n", c.Camera, c.Time); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "LUT_1D_SIZE", size); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(w, "DOMAIN_MIN 0.0 0.0 0.0\nDOMAIN_MAX 1.0 1.0 1.0"); err != nil {
		return err
	}
	mults := [3]float64{c.MultR, c.MultG, c.MultB}
	for i := 0; i < size; i++ {
		s := float64(i) / float64(size-1)
		lin := color.SRGBToLinear(s)
		var enc [3]float64
		for ch := 0; ch < 3; ch++ {
			corrected := knee(lin*mults[ch], c.KneeStart, softKnee)
			enc[ch] = clamp01(color.LinearToSRGB(corrected))
		}
		if _, err := fmt.Fprintf(w, "%.6f %.6f %.6f\n", enc[0], enc[1], enc[2]); err != nil {
			return err
		}
	}
	return nil
}

const softKnee = 0.25

func clamp01(v float64) float64 { return math.Min(1, math.Max(0, v)) }
