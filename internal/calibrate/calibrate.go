package calibrate

import (
	"fmt"
	"math"
	"sort"

	"horizoncal/internal/model"
)

type Options struct {
	DriftWindowNS int64
}

type ErrorStats struct {
	RMSE   float64 `json:"rmse_deg"`
	MAE    float64 `json:"mae_deg"`
	MaxAbs float64 `json:"max_abs_deg"`
	P95Abs float64 `json:"p95_abs_deg"`
	Bias   float64 `json:"bias_deg"`
	Count  int     `json:"count"`
}

type MotionStats struct {
	PeakToPeakDeg float64 `json:"peak_to_peak_deg"`
	RMSDeg        float64 `json:"rms_deg"`
	MaxAbsDeg     float64 `json:"max_abs_deg"`
	NetDeg        float64 `json:"net_deg"`
	MaxRateDegPS  float64 `json:"max_rate_deg_per_s"`
}

type Result struct {
	Rows           []model.Row
	PreError       ErrorStats
	PostError      ErrorStats
	HorizonDrift   MotionStats
	RealMotion     MotionStats
	ImprovementPct float64
	DominantMotion string
}

// Run estimates only the slow component of the IMU/horizon residual as drift.
// Fast roll changes therefore remain in the corrected stabilizer angle and are
// not mistaken for drift during an intentional pan.
func Run(mapped []model.MappedFrame, opts Options) (Result, error) {
	if opts.DriftWindowNS <= 0 {
		opts.DriftWindowNS = 2_000_000_000
	}
	var valid []int
	for i := range mapped {
		if mapped[i].Valid {
			valid = append(valid, i)
		}
	}
	if len(valid) < 3 {
		return Result{}, fmt.Errorf("only %d frames overlap the IMU log", len(valid))
	}

	times := make([]int64, len(valid))
	imuRoll := make([]float64, len(valid))
	horizon := make([]float64, len(valid))
	rawErr := make([]float64, len(valid))
	for k, idx := range valid {
		times[k] = mapped[idx].ScanoutIMUNS
		imuRoll[k] = mapped[idx].IMURollDeg
		horizon[k] = mapped[idx].HorizonDeg
		rawErr[k] = wrap180(imuRoll[k] - horizon[k])
		if k > 0 {
			rawErr[k] = unwrapPair(rawErr[k-1], rawErr[k])
		}
	}

	half := opts.DriftWindowNS / 2
	drift := smoothRobust(times, rawErr, half)
	horizonTrend := smoothRobust(times, horizon, half)
	motion := make([]float64, len(valid))
	for k := range motion {
		motion[k] = horizon[k] - horizonTrend[k]
	}

	rows := make([]model.Row, len(mapped))
	pre := make([]float64, 0, len(valid))
	post := make([]float64, 0, len(valid))
	for i := range mapped {
		rows[i] = model.Row{MappedFrame: mapped[i]}
	}
	for k, idx := range valid {
		e := rawErr[k]
		corrected := imuRoll[k] - drift[k]
		postErr := wrap180(corrected - horizon[k])
		rows[idx].RawErrorDeg = wrap180(e)
		rows[idx].DriftDeg = drift[k]
		rows[idx].CorrectedRollDeg = corrected
		rows[idx].CalibratedErrorDeg = postErr
		rows[idx].RealMotionDeg = motion[k]
		pre = append(pre, e)
		post = append(post, postErr)
	}

	res := Result{
		Rows:         rows,
		PreError:     errorStats(pre),
		PostError:    errorStats(post),
		HorizonDrift: motionStats(times, drift, true),
		RealMotion:   motionStats(times, motion, false),
	}
	if res.PreError.RMSE > 1e-12 {
		res.ImprovementPct = (res.PreError.RMSE - res.PostError.RMSE) / res.PreError.RMSE * 100
	}
	if res.HorizonDrift.RMSDeg >= res.RealMotion.RMSDeg {
		res.DominantMotion = "horizon_drift"
	} else {
		res.DominantMotion = "real_motion"
	}
	return res, nil
}

func wrap180(v float64) float64 {
	v = math.Mod(v+180, 360)
	if v < 0 {
		v += 360
	}
	return v - 180
}

func unwrapPair(prev, cur float64) float64 {
	return prev + wrap180(cur-prev)
}

func errorStats(v []float64) ErrorStats {
	if len(v) == 0 {
		return ErrorStats{}
	}
	abs := make([]float64, len(v))
	var sum, sumSq float64
	for i, x := range v {
		a := math.Abs(x)
		abs[i] = a
		sum += x
		sumSq += x * x
	}
	sort.Float64s(abs)
	p95 := abs[int(math.Ceil(0.95*float64(len(abs))))-1]
	return ErrorStats{
		RMSE:   math.Sqrt(sumSq / float64(len(v))),
		MAE:    sumAbs(abs) / float64(len(v)),
		MaxAbs: abs[len(abs)-1],
		P95Abs: p95,
		Bias:   sum / float64(len(v)),
		Count:  len(v),
	}
}

func motionStats(t []int64, v []float64, drift bool) MotionStats {
	if len(v) == 0 {
		return MotionStats{}
	}
	var sumSq, maxAbs, maxRate float64
	for i, x := range v {
		sumSq += x * x
		maxAbs = math.Max(maxAbs, math.Abs(x))
		if i > 0 {
			dt := float64(t[i]-t[i-1]) / 1e9
			if dt > 0 {
				maxRate = math.Max(maxRate, math.Abs(v[i]-v[i-1])/dt)
			}
		}
	}
	pp := v[0]
	for _, x := range v[1:] {
		pp = math.Max(pp, x)
	}
	lo := v[0]
	for _, x := range v[1:] {
		lo = math.Min(lo, x)
	}
	net := v[len(v)-1] - v[0]
	return MotionStats{
		PeakToPeakDeg: pp - lo,
		RMSDeg:        math.Sqrt(sumSq / float64(len(v))),
		MaxAbsDeg:     maxAbs,
		NetDeg:        net,
		MaxRateDegPS:  maxRate,
	}
}

func sumAbs(v []float64) float64 {
	var s float64
	for _, x := range v {
		s += x
	}
	return s
}
