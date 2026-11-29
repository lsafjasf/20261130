// Package dsp contains the small signal-processing primitives used by the
// analyzer. It deliberately has no dependencies outside the standard library.
package dsp

import (
	"fmt"
	"math"
)

type FFT struct {
	n       int
	reverse []int
	cos     []float64
	sin     []float64
}

func NewFFT(n int) (*FFT, error) {
	if n < 2 || n&(n-1) != 0 {
		return nil, fmt.Errorf("FFT size must be a power of two, got %d", n)
	}
	bits := int(math.Log2(float64(n)) + 0.5)
	reverse := make([]int, n)
	for i := 0; i < n; i++ {
		reverse[i] = reverseBits(i, bits)
	}
	cos := make([]float64, n/2)
	sin := make([]float64, n/2)
	for i := range cos {
		angle := -2 * math.Pi * float64(i) / float64(n)
		cos[i] = math.Cos(angle)
		sin[i] = math.Sin(angle)
	}
	return &FFT{n: n, reverse: reverse, cos: cos, sin: sin}, nil
}

func (f *FFT) Size() int { return f.n }

// Forward performs an in-place complex FFT.
func (f *FFT) Forward(re, im []float64) {
	if len(re) != f.n || len(im) != f.n {
		panic("dsp: FFT buffer size mismatch")
	}
	for i, j := range f.reverse {
		if i < j {
			re[i], re[j] = re[j], re[i]
			im[i], im[j] = im[j], im[i]
		}
	}
	for size := 2; size <= f.n; size <<= 1 {
		half := size >> 1
		stride := f.n / size
		for start := 0; start < f.n; start += size {
			for j := 0; j < half; j++ {
				wr := f.cos[j*stride]
				wi := f.sin[j*stride]
				a := start + j
				b := a + half
				tr := wr*re[b] - wi*im[b]
				ti := wr*im[b] + wi*re[b]
				re[b] = re[a] - tr
				im[b] = im[a] - ti
				re[a] += tr
				im[a] += ti
			}
		}
	}
}

// Inverse performs an in-place complex inverse FFT, including 1/N scaling.
func (f *FFT) Inverse(re, im []float64) {
	for i := range im {
		im[i] = -im[i]
	}
	f.Forward(re, im)
	scale := 1 / float64(f.n)
	for i := 0; i < f.n; i++ {
		re[i] *= scale
		im[i] = -im[i] * scale
	}
}

func reverseBits(value, bits int) int {
	var out int
	for i := 0; i < bits; i++ {
		out = (out << 1) | (value & 1)
		value >>= 1
	}
	return out
}

func NextPowerOfTwo(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}
