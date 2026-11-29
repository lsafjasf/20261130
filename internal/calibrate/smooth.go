package calibrate

import (
	"math"
	"sort"
)

// smoothRobust first removes isolated horizon/IMU outliers with a running
// median, then applies a tricube local-linear fit. The linear term prevents an
// edge bias when the drift is a ramp.
func smoothRobust(t []int64, y []float64, halfNS int64) []float64 {
	if len(y) == 0 || halfNS <= 0 {
		return append([]float64(nil), y...)
	}
	median := make([]float64, len(y))
	for i := range y {
		l, r := windowBounds(t, i, halfNS)
		buf := append([]float64(nil), y[l:r+1]...)
		sort.Float64s(buf)
		m := len(buf) / 2
		if len(buf)%2 == 0 {
			median[i] = (buf[m-1] + buf[m]) / 2
		} else {
			median[i] = buf[m]
		}
	}

	out := make([]float64, len(y))
	for i := range median {
		l, r := windowBounds(t, i, halfNS)
		var sw, st, st2, sy, sty float64
		center := t[i]
		radius := float64(halfNS) / 1e9
		for j := l; j <= r; j++ {
			dt := float64(t[j]-center) / 1e9
			if math.Abs(dt) > radius {
				continue
			}
			u := math.Abs(dt) / radius
			w := 1 - u*u*u
			w *= w * w
			sw += w
			st += w * dt
			st2 += w * dt * dt
			sy += w * median[j]
			sty += w * dt * median[j]
		}
		den := sw*st2 - st*st
		if sw < 1e-12 || math.Abs(den) < 1e-15 {
			if sw > 0 {
				out[i] = sy / sw
			} else {
				out[i] = median[i]
			}
			continue
		}
		out[i] = (sy*st2 - st*sty) / den
	}
	return out
}

func windowBounds(t []int64, i int, halfNS int64) (int, int) {
	lo, hi := t[i]-halfNS, t[i]+halfNS
	l := sort.Search(len(t), func(j int) bool { return t[j] >= lo })
	r := sort.Search(len(t), func(j int) bool { return t[j] > hi }) - 1
	if l < 0 {
		l = 0
	}
	if r >= len(t) {
		r = len(t) - 1
	}
	return l, r
}
