package color

import (
	"math"
	"testing"
)

func TestSRGBRoundTrip(t *testing.T) {
	for _, v := range []float64{0, 0.001, 0.04, 0.18, 0.5, 0.9, 1} {
		back := LinearToSRGB(SRGBToLinear(v))
		if math.Abs(back-v) > 1e-12 {
			t.Fatalf("round trip mismatch at %.3f: got %.6f", v, back)
		}
	}
}

func TestNeutralGate(t *testing.T) {
	if !IsNeutral(RGB{0.4, 0.4, 0.4}, 0.05) {
		t.Fatal("gray patch rejected")
	}
	if IsNeutral(RGB{0.5, 0.35, 0.28}, 0.05) {
		t.Fatal("chromatic patch accepted as neutral")
	}
	if IsNeutral(RGB{0, 0, 0}, 0.05) {
		t.Fatal("black patch accepted")
	}
}

func TestSkinGate(t *testing.T) {
	skin := RGB{R: SRGBToLinear(0.72), G: SRGBToLinear(0.5), B: SRGBToLinear(0.4)}
	if !IsSkin(skin) {
		t.Fatal("typical skin tone rejected")
	}
	grass := RGB{R: SRGBToLinear(0.2), G: SRGBToLinear(0.55), B: SRGBToLinear(0.15)}
	if IsSkin(grass) {
		t.Fatal("green patch accepted as skin")
	}
}

func TestMeanStdMedian(t *testing.T) {
	xs := []RGB{{0.1, 0.1, 0.1}, {0.2, 0.2, 0.2}, {0.3, 0.3, 0.3}}
	m := Mean(xs)
	if math.Abs(m.G-0.2) > 1e-12 {
		t.Fatalf("mean wrong: %v", m)
	}
	s := Std(xs)
	if s.G <= 0 {
		t.Fatal("std should be positive")
	}
	if math.Abs(MedianLuma(xs)-Luma(RGB{0.2, 0.2, 0.2})) > 1e-12 {
		t.Fatal("median wrong")
	}
}
