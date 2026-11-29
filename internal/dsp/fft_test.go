package dsp

import (
	"math"
	"testing"
)

func TestFFTImpulseAndRoundTrip(t *testing.T) {
	fft, err := NewFFT(64)
	if err != nil {
		t.Fatal(err)
	}
	re := make([]float64, 64)
	im := make([]float64, 64)
	original := make([]float64, 64)
	re[3] = 0.75
	original[3] = re[3]
	fft.Forward(re, im)
	for i := 0; i < 64; i++ {
		wantRe := 0.75 * math.Cos(-2*math.Pi*float64(3*i)/64)
		wantIm := 0.75 * math.Sin(-2*math.Pi*float64(3*i)/64)
		if math.Abs(re[i]-wantRe) > 1e-10 || math.Abs(im[i]-wantIm) > 1e-10 {
			t.Fatalf("bin %d = (%g,%g), want (%g,%g)", i, re[i], im[i], wantRe, wantIm)
		}
	}
	fft.Inverse(re, im)
	if math.Abs(re[3]-original[3]) > 1e-10 || math.Abs(im[3]) > 1e-10 {
		t.Fatalf("round trip mismatch: (%g,%g)", re[3], im[3])
	}
}

func TestNextPowerOfTwo(t *testing.T) {
	cases := map[int]int{0: 1, 1: 1, 2: 2, 3: 4, 17: 32, 2048: 2048}
	for in, want := range cases {
		if got := NextPowerOfTwo(in); got != want {
			t.Fatalf("NextPowerOfTwo(%d)=%d, want %d", in, got, want)
		}
	}
}
