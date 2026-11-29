package bounceaudit

import "math"

type Difference struct {
	Found       bool
	Index       int
	Left        float64
	Right       float64
	LeftExists  bool
	RightExists bool
	LengthOnly  bool
}

func FirstDifference(left, right []float64) Difference {
	common := min(len(left), len(right))
	for i := 0; i < common; i++ {
		if math.Float64bits(left[i]) != math.Float64bits(right[i]) {
			return Difference{
				Found:       true,
				Index:       i,
				Left:        left[i],
				Right:       right[i],
				LeftExists:  true,
				RightExists: true,
			}
		}
	}
	if len(left) != len(right) {
		d := Difference{
			Found:       true,
			Index:       common,
			LeftExists:  common < len(left),
			RightExists: common < len(right),
			LengthOnly:  true,
		}
		if d.LeftExists {
			d.Left = left[common]
		}
		if d.RightExists {
			d.Right = right[common]
		}
		return d
	}
	return Difference{Index: -1}
}

type Stats struct {
	Samples      int
	Peak         float64
	RMS          float64
	FirstNonZero int
	LastNonZero  int
}

func Measure(samples []float64) Stats {
	s := Stats{Samples: len(samples), FirstNonZero: -1, LastNonZero: -1}
	var sumSquares float64
	for i, sample := range samples {
		magnitude := math.Abs(sample)
		if magnitude > s.Peak {
			s.Peak = magnitude
		}
		if sample != 0 {
			if s.FirstNonZero == -1 {
				s.FirstNonZero = i
			}
			s.LastNonZero = i
		}
		sumSquares += sample * sample
	}
	if len(samples) > 0 {
		s.RMS = math.Sqrt(sumSquares / float64(len(samples)))
	}
	return s
}

func LoudnessDeltaDB(left, right Stats) float64 {
	if left.RMS == 0 || right.RMS == 0 {
		return math.NaN()
	}
	return 20 * math.Log10(left.RMS/right.RMS)
}

type Report struct {
	Timeline           Timeline
	Realtime           RenderResult
	Offline            RenderResult
	RealtimeStats      Stats
	OfflineStats       Stats
	FirstDifference    Difference
	FinalStateEqual    bool
	BoundaryStateEqual bool
	Exact              bool
}

func Audit(src []float64, cfg Config, realtimeBlock, offlineBuffer int) (Report, error) {
	realtime, err := RenderRealtime(src, cfg, realtimeBlock)
	if err != nil {
		return Report{}, err
	}
	offline, err := RenderOffline(src, cfg, offlineBuffer)
	if err != nil {
		return Report{}, err
	}
	diff := FirstDifference(realtime.Samples, offline.Samples)
	return Report{
		Timeline:           cfg.Timeline(len(src)),
		Realtime:           realtime,
		Offline:            offline,
		RealtimeStats:      Measure(realtime.Samples),
		OfflineStats:       Measure(offline.Samples),
		FirstDifference:    diff,
		FinalStateEqual:    realtime.Final == offline.Final,
		BoundaryStateEqual: boundariesEqual(realtime.Boundaries, offline.Boundaries),
		Exact:              !diff.Found && realtime.Final == offline.Final,
	}, nil
}

func boundariesEqual(left, right []BoundaryState) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
