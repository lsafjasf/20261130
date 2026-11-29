package main

import (
	"encoding/binary"
	"math"
	"os"
)

const envRate = 100

func loadPCM(path string) ([]float64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	n := len(raw) / 2
	s := make([]float64, n)
	for i := 0; i < n; i++ {
		s[i] = float64(int16(binary.LittleEndian.Uint16(raw[i*2:]))) / 32768.0
	}
	return s, nil
}

func envelope(pcm []float64) []float64 {
	win := refSampleRate / envRate
	n := len(pcm) / win
	env := make([]float64, n)
	for i := 0; i < n; i++ {
		var e float64
		for j := 0; j < win; j++ {
			v := pcm[i*win+j]
			e += v * v
		}
		env[i] = 10 * math.Log10(e/float64(win)+1e-12)
	}
	return env
}

// xcorrOffset 归一化互相关求时移, 返回 offset 使 a[t] ≈ b[t+offset]。
func xcorrOffset(a, b []float64) (int, float64) {
	mean := func(x []float64) float64 {
		var s float64
		for _, v := range x {
			s += v
		}
		return s / float64(len(x))
	}
	ma, mb := mean(a), mean(b)
	ca := make([]float64, len(a))
	cb := make([]float64, len(b))
	for i := range a {
		ca[i] = a[i] - ma
	}
	for i := range b {
		cb[i] = b[i] - mb
	}
	best, bestScore := 0, -2.0
	for off := -len(b) + 1; off < len(a); off++ {
		var num, da, db float64
		lo := max(0, off)
		hi := min(len(a), len(b)+off)
		for t := lo; t < hi; t++ {
			num += ca[t] * cb[t-off]
			da += ca[t] * ca[t]
			db += cb[t-off] * cb[t-off]
		}
		if da == 0 || db == 0 {
			continue
		}
		score := num / math.Sqrt(da*db)
		if score > bestScore {
			bestScore, best = score, off
		}
	}
	return best, bestScore
}

// detectOnsets 声音事件: 包络从低电平快速上升超过阈值。
func detectOnsets(env []float64) []float64 {
	if len(env) < 3 {
		return nil
	}
	var events []float64
	const riseDB = 12.0
	const floorDB = -55.0
	lastEvent := -envRate
	for i := 1; i < len(env); i++ {
		if env[i]-env[i-1] > riseDB && env[i] > floorDB && i-lastEvent >= envRate/2 {
			events = append(events, float64(i)/envRate)
			lastEvent = i
		}
	}
	return events
}
