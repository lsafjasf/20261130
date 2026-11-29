package align

import (
	"fmt"
	"math"
	"sort"

	"horizoncal/internal/model"
)

type Options struct {
	CoarseStepNS     int64
	FineStepNS       int64
	MaxFitPoints     int
	MaxScaleErrorPPM float64
}

type point struct {
	prev, cur, next int
	slope           float64
}

// EstimateMapping finds imu_ns = imu_at_anchor_ns + scale*(video_ns-anchor)
// from the motion shared by horizon observations and IMU roll. It does not
// use either stream's first timestamp as a common origin.
func EstimateMapping(imu []model.IMUSample, frames []model.Frame, opts Options) (model.Mapping, error) {
	if opts.CoarseStepNS <= 0 {
		opts.CoarseStepNS = 20_000_000
	}
	if opts.FineStepNS <= 0 {
		opts.FineStepNS = 500_000
	}
	if opts.MaxFitPoints <= 0 || opts.MaxFitPoints > 2048 {
		opts.MaxFitPoints = 1024
	}
	if len(imu) < 3 || len(frames) < 5 {
		return model.Mapping{}, fmt.Errorf("alignment needs at least 3 IMU samples and 5 frames")
	}

	period, ok := medianFramePeriod(frames)
	if !ok {
		return model.Mapping{}, fmt.Errorf("cannot estimate frame period")
	}
	imuPeriod := medianSpacing(imu)
	if imuPeriod <= 0 {
		return model.Mapping{}, fmt.Errorf("cannot estimate IMU period")
	}

	videoAnchor := frames[0].ScanoutNS
	imuAnchor := imu[0].TimeNS
	v := make([]float64, len(frames))
	for i, f := range frames {
		v[i] = float64(f.ScanoutNS-videoAnchor) / 1e9
	}
	var motion float64
	all := make([]point, 0, len(frames)-2)
	for i := 1; i < len(frames)-1; i++ {
		prevGap := frames[i].ScanoutNS - frames[i-1].ScanoutNS
		nextGap := frames[i+1].ScanoutNS - frames[i].ScanoutNS
		if prevGap > period*3/2 || nextGap > period*3/2 {
			continue
		}
		dt := v[i+1] - v[i-1]
		if dt <= 0 {
			continue
		}
		slope := (frames[i+1].HorizonDeg - frames[i-1].HorizonDeg) / dt
		motion += math.Abs(slope)
		all = append(all, point{prev: i - 1, cur: i, next: i + 1, slope: slope})
	}
	if len(all) < 4 || motion < 1e-6 {
		return model.Mapping{}, fmt.Errorf("horizon has insufficient angular motion to align clocks")
	}
	fit := decimatePoints(all, opts.MaxFitPoints)

	frameSpan := v[len(v)-1] - v[0]
	imuSpan := float64(imu[len(imu)-1].TimeNS-imu[0].TimeNS) / 1e9
	margin := math.Max(0.1, float64(period)*2/1e9)
	lo := -frameSpan - margin
	hi := imuSpan + margin
	coarseStep := float64(opts.CoarseStepNS) / 1e9
	bestOff, bestCorr := searchOffset(fit, v, imu, lo, hi, coarseStep, 1, imuPeriod)
	if bestCorr <= -2 {
		return model.Mapping{}, fmt.Errorf("horizon/IMU motion is too weak for a reliable clock fit")
	}
	fineLo := bestOff - coarseStep
	fineHi := bestOff + coarseStep
	fineStep := float64(opts.FineStepNS) / 1e9
	bestOff, bestCorr = searchOffset(fit, v, imu, fineLo, fineHi, fineStep, 1, imuPeriod)

	scale, adjustedOff, _ := refineScale(fit, v, imu, bestOff, opts, imuPeriod)
	if math.Abs(scale-1) > 1e-9 {
		near := math.Max(0.1, frameSpan*math.Abs(scale-1)*1.5)
		bestOff, bestCorr = searchOffset(fit, v, imu, adjustedOff-near, adjustedOff+near, fineStep, scale, imuPeriod)
		if math.Abs(bestOff-adjustedOff) > near {
			scale = 1
			bestOff, bestCorr = searchOffset(fit, v, imu, adjustedOff-near, adjustedOff+near, fineStep, 1, imuPeriod)
		}
	}
	if bestCorr < 0.15 {
		return model.Mapping{}, fmt.Errorf("weak horizon/IMU correlation (%.2f); check column signs and units", bestCorr)
	}

	return model.Mapping{
		VideoAnchorNS: videoAnchor,
		IMUAtAnchorNS: imuAnchor + int64(math.Round(bestOff*1e9)),
		Scale:         scale,
		Correlation:   bestCorr,
		FitPoints:     len(fit),
		Mode:          "motion-cross-correlation",
	}, nil
}

func medianFramePeriod(frames []model.Frame) (int64, bool) {
	d := make([]int64, 0, len(frames)-1)
	for i := 1; i < len(frames); i++ {
		if v := frames[i].ScanoutNS - frames[i-1].ScanoutNS; v > 0 {
			d = append(d, v)
		}
	}
	if len(d) == 0 {
		return 0, false
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2], true
}

func decimatePoints(in []point, max int) []point {
	if len(in) <= max {
		return in
	}
	out := make([]point, 0, max)
	for i := 0; i < max; i++ {
		idx := int(math.Round(float64(i) * float64(len(in)-1) / float64(max-1)))
		if len(out) == 0 || idx != out[len(out)-1].cur {
			out = append(out, in[idx])
		}
	}
	return out
}

func searchOffset(points []point, v []float64, imu []model.IMUSample,
	lo, hi, step, scale float64, imuPeriod int64) (float64, float64) {

	if step <= 0 {
		return 0, -3
	}
	bestOff, bestCorr := 0.0, -2.0
	bestScore := -2.0
	bestN := 0
	for off := lo; off <= hi+step*0.25; off += step {
		corr, n := offsetCorrelation(points, v, imu, off, scale, imuPeriod)
		if n < 4 {
			continue
		}
		// A tiny sliver of overlap can produce a spuriously perfect
		// correlation. Reward temporal coverage as well as waveform match.
		score := corr * math.Sqrt(float64(n)/float64(len(points)))
		if score > bestScore || (math.Abs(score-bestScore) < 1e-12 && n > bestN) {
			bestOff, bestCorr, bestScore, bestN = off, corr, score, n
		}
	}
	return bestOff, bestCorr
}

func offsetCorrelation(points []point, v []float64, imu []model.IMUSample,
	off, scale float64, imuPeriod int64) (float64, int) {

	xs := make([]float64, 0, len(points))
	ys := make([]float64, 0, len(points))
	maxGap := imuPeriod * 3
	for _, p := range points {
		tPrev := imu[0].TimeNS + int64(math.Round((scale*v[p.prev]+off)*1e9))
		tNext := imu[0].TimeNS + int64(math.Round((scale*v[p.next]+off)*1e9))
		rPrev, gPrev, okPrev := RollAt(imu, tPrev)
		rNext, gNext, okNext := RollAt(imu, tNext)
		if !okPrev || !okNext || gPrev > maxGap || gNext > maxGap {
			continue
		}
		dt := v[p.next] - v[p.prev]
		if dt <= 0 {
			continue
		}
		xs = append(xs, p.slope)
		ys = append(ys, (rNext-rPrev)/dt)
	}
	return correlation(xs, ys)
}

func refineScale(points []point, v []float64, imu []model.IMUSample,
	baseOff float64, opts Options, imuPeriod int64) (float64, float64, float64) {

	if opts.MaxScaleErrorPPM <= 0 || len(points) < 24 {
		return 1, baseOff, 0
	}
	split := len(points) / 2
	left, right := points[:split], points[split:]
	mid := func(ps []point) float64 {
		var sum float64
		for _, p := range ps {
			sum += v[p.cur]
		}
		return sum / float64(len(ps))
	}
	c0, c1 := mid(left), mid(right)
	if c1-c0 < 8 {
		return 1, baseOff, 0
	}
	radius := math.Max(0.25, (c1-c0)*0.02)
	step := 1e-3
	b0, q0 := searchOffset(left, v, imu, baseOff-radius, baseOff+radius, step, 1, imuPeriod)
	b1, q1 := searchOffset(right, v, imu, baseOff-radius, baseOff+radius, step, 1, imuPeriod)
	if q0 < 0.45 || q1 < 0.45 {
		return 1, baseOff, 0
	}
	scale := 1 + (b1-b0)/(c1-c0)
	maxErr := opts.MaxScaleErrorPPM * 1e-6
	if math.Abs(scale-1) < 20e-6 || math.Abs(scale-1) > maxErr {
		return 1, baseOff, 0
	}
	return scale, b0 - (scale-1)*c0, math.Min(q0, q1)
}
