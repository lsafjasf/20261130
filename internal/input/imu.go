package input

import (
	"fmt"
	"math"
	"sort"

	"horizoncal/internal/model"
)

// LoadIMU reads timestamp/roll CSV input. Headerless input is interpreted as
// time_ns,roll_deg when the first timestamp is above 1e12, otherwise as
// time_s,roll_deg.
func LoadIMU(path string) ([]model.IMUSample, error) {
	t, err := readTable(path)
	if err != nil {
		return nil, err
	}

	timeCol, seconds, timeName := pickTimeColumn(t)
	rollCol := t.col("roll_deg", "roll", "angle_deg", "angle")
	firstDataRow := 0
	if !t.hasHeader() {
		timeCol, seconds, timeName = 0, false, "timestamp"
		rollCol = 1
		seconds = headerlessTimesAreSeconds(t.rows, timeCol)
	} else if timeCol < 0 || rollCol < 0 {
		return nil, fmt.Errorf("%s: IMU CSV needs timestamp and roll_deg columns", path)
	}

	out := make([]model.IMUSample, 0, len(t.rows)-firstDataRow)
	for i := firstDataRow; i < len(t.rows); i++ {
		row := t.rows[i]
		ts, err := parseTimeCell(t.value(row, timeCol), seconds, i, timeName)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		roll, err := parseFloatCell(t.value(row, rollCol), "roll_deg", i)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		out = append(out, model.IMUSample{TimeNS: ts, RollDeg: roll})
	}
	out, err = normalizeIMU(out)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return out, nil
}

func headerlessTimesAreSeconds(rows [][]string, col int) bool {
	values := make([]float64, 0, len(rows))
	for i, row := range rows {
		if i >= 64 {
			break
		}
		v, err := parseNumber(row[col])
		if err != nil {
			continue
		}
		if math.Abs(v) >= 1e12 {
			return false
		}
		values = append(values, v)
	}
	if len(values) == 0 {
		return false
	}
	if len(values) < 2 {
		return math.Abs(values[0]) < 1e12
	}
	diffs := make([]float64, 0, len(values)-1)
	for i := 1; i < len(values); i++ {
		if d := values[i] - values[i-1]; d > 0 {
			diffs = append(diffs, d)
		}
	}
	if len(diffs) == 0 {
		return false
	}
	sort.Float64s(diffs)
	return diffs[len(diffs)/2] < 0.5
}

func normalizeIMU(samples []model.IMUSample) ([]model.IMUSample, error) {
	if len(samples) < 2 {
		return nil, fmt.Errorf("need at least two IMU samples")
	}
	sort.SliceStable(samples, func(i, j int) bool {
		return samples[i].TimeNS < samples[j].TimeNS
	})

	n := 0
	for _, s := range samples {
		if n > 0 {
			if s.TimeNS == samples[n-1].TimeNS {
				samples[n-1].RollDeg = (samples[n-1].RollDeg + s.RollDeg) / 2
				continue
			}
			if s.TimeNS < samples[n-1].TimeNS {
				return nil, fmt.Errorf("timestamps are not monotonically sortable")
			}
			s.RollDeg = unwrapPair(samples[n-1].RollDeg, s.RollDeg)
		}
		samples[n] = s
		n++
	}
	samples = samples[:n]
	if len(samples) < 2 {
		return nil, fmt.Errorf("need at least two distinct IMU timestamps")
	}
	return samples, nil
}

func unwrapPair(prev, cur float64) float64 {
	d := math.Mod(cur-prev+180, 360)
	if d < 0 {
		d += 360
	}
	return prev + d - 180
}
