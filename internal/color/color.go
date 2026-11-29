// Package color holds scene-light color helpers used by the shading tracker.
// All math happens in linear scene light; camera inputs are assumed to be sRGB
// encoded unless the caller marks them linear.
package color

import "math"

// RGB is a linear-light RGB triple, channel range roughly [0,1].
type RGB struct {
	R, G, B float64
}

// SRGBToLinear decodes one sRGB-encoded channel to linear scene light.
func SRGBToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// LinearToSRGB encodes one linear channel back to sRGB.
func LinearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(math.Max(c, 0), 1/2.4) - 0.055
}

// Encode converts a linear triple to sRGB, clipping to [0,1].
func Encode(p RGB) (r, g, b float64) {
	clamp := func(v float64) float64 { return math.Min(1, math.Max(0, v)) }
	return clamp(LinearToSRGB(p.R)), clamp(LinearToSRGB(p.G)), clamp(LinearToSRGB(p.B))
}

// Luma is the Rec.709 relative luminance in linear light.
func Luma(p RGB) float64 {
	return 0.2126*p.R + 0.7152*p.G + 0.0722*p.B
}

// Sample is one measured pixel or patch mean in linear light.
type Sample = RGB

// Mean returns the arithmetic mean of a sample set.
func Mean(xs []Sample) RGB {
	var m RGB
	if len(xs) == 0 {
		return m
	}
	for _, s := range xs {
		m.R += s.R
		m.G += s.G
		m.B += s.B
	}
	n := float64(len(xs))
	m.R /= n
	m.G /= n
	m.B /= n
	return m
}

// Std returns per-channel sample standard deviation (0 for n<2).
func Std(xs []Sample) RGB {
	var s RGB
	if len(xs) < 2 {
		return s
	}
	m := Mean(xs)
	for _, x := range xs {
		s.R += (x.R - m.R) * (x.R - m.R)
		s.G += (x.G - m.G) * (x.G - m.G)
		s.B += (x.B - m.B) * (x.B - m.B)
	}
	n := float64(len(xs) - 1)
	return RGB{R: math.Sqrt(s.R / n), G: math.Sqrt(s.G / n), B: math.Sqrt(s.B / n)}
}

// MedianLuma returns the median luminance, robust against a few bad pixels.
func MedianLuma(xs []Sample) float64 {
	if len(xs) == 0 {
		return 0
	}
	ls := make([]float64, len(xs))
	for i, s := range xs {
		ls[i] = Luma(s)
	}
	// insertion-free simple sort; slices.Sort keeps us in stdlib.
	for i := 1; i < len(ls); i++ {
		for j := i; j > 0 && ls[j-1] > ls[j]; j-- {
			ls[j-1], ls[j] = ls[j], ls[j-1]
		}
	}
	mid := len(ls) / 2
	if len(ls)%2 == 1 {
		return ls[mid]
	}
	return (ls[mid-1] + ls[mid]) / 2
}

// IsNeutral reports whether a linear sample is chromatically neutral within a
// tolerance, as expected from a gray card. tol is max relative channel spread.
func IsNeutral(s RGB, tol float64) bool {
	l := Luma(s)
	if l <= 1e-5 {
		return false
	}
	spread := math.Max(math.Abs(s.R-l), math.Max(math.Abs(s.G-l), math.Abs(s.B-l))) / l
	return spread <= tol
}

// IsSkin is a conservative skin gate in sRGB space (HSV-style rule plus a
// brightness floor), following the classic peer-reviewed pixel heuristic.
func IsSkin(lin RGB) bool {
	r, g, b := Encode(lin)
	if !(r > 0.18 && r > g && g > b) {
		return false
	}
	mx := math.Max(r, math.Max(g, b))
	mn := math.Min(r, math.Min(g, b))
	if mx-mn < 0.02 {
		return false
	}
	// hue in [0,50] degrees: max is red, blue is min, green within range.
	hue := 60.0 * ((g - b) / (mx - mn))
	if hue < 0 {
		hue += 360
	}
	return hue <= 50
}
