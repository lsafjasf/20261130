package align

import (
	"math"
	"sort"

	"horizoncal/internal/model"
)

// RollAt linearly interpolates roll at an IMU-clock timestamp. The returned
// gap is the largest native IMU sample spacing crossed by the interpolation.
func RollAt(samples []model.IMUSample, tNS int64) (roll float64, gapNS int64, ok bool) {
	if len(samples) == 0 || tNS < samples[0].TimeNS || tNS > samples[len(samples)-1].TimeNS {
		return 0, 0, false
	}
	j := sort.Search(len(samples), func(i int) bool {
		return samples[i].TimeNS >= tNS
	})
	if j < len(samples) && samples[j].TimeNS == tNS {
		return samples[j].RollDeg, 0, true
	}
	if j == 0 || j == len(samples) {
		return 0, 0, false
	}
	a, b := samples[j-1], samples[j]
	span := b.TimeNS - a.TimeNS
	if span <= 0 {
		return 0, 0, false
	}
	f := float64(tNS-a.TimeNS) / float64(span)
	return a.RollDeg + f*(b.RollDeg-a.RollDeg), span, true
}

func medianSpacing(samples []model.IMUSample) int64 {
	if len(samples) < 2 {
		return 0
	}
	d := make([]int64, 0, len(samples)-1)
	for i := 1; i < len(samples); i++ {
		if v := samples[i].TimeNS - samples[i-1].TimeNS; v > 0 {
			d = append(d, v)
		}
	}
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2]
}

func correlation(x, y []float64) (float64, int) {
	n := len(x)
	if n != len(y) || n < 3 {
		return 0, 0
	}
	var sx, sy float64
	for i := 0; i < n; i++ {
		sx += x[i]
		sy += y[i]
	}
	mx, my := sx/float64(n), sy/float64(n)
	var vx, vy, cxy float64
	for i := 0; i < n; i++ {
		dx, dy := x[i]-mx, y[i]-my
		vx += dx * dx
		vy += dy * dy
		cxy += dx * dy
	}
	if vx < 1e-18 || vy < 1e-18 {
		return 0, n
	}
	return cxy / math.Sqrt(vx*vy), n
}
