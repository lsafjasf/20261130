package audit

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
)

// LoadSamples reads lens metadata samples from a JSON array file.
func LoadSamples(path string) ([]Sample, error) {
	var v []Sample
	if err := loadJSON(path, &v); err != nil {
		return nil, err
	}
	sort.Slice(v, func(i, j int) bool { return v[i].Time < v[j].Time })
	return v, nil
}

// LoadCuts reads cut points from a JSON array file.
func LoadCuts(path string) ([]Cut, error) {
	var v []Cut
	if err := loadJSON(path, &v); err != nil {
		return nil, err
	}
	sort.Slice(v, func(i, j int) bool { return v[i].Time < v[j].Time })
	return v, nil
}

// LoadFollowFocus reads the external follow-focus log from a JSON array file.
func LoadFollowFocus(path string) ([]FollowFocusEntry, error) {
	var v []FollowFocusEntry
	if err := loadJSON(path, &v); err != nil {
		return nil, err
	}
	sort.Slice(v, func(i, j int) bool { return v[i].Time < v[j].Time })
	return v, nil
}

func loadJSON(path string, dst any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if err := json.Unmarshal(data, dst); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	return nil
}

func approxEqRel(a, b, relTol float64) bool {
	d := a - b
	if d < 0 {
		d = -d
	}
	m := a
	if b > m {
		m = b
	}
	if m < 1 {
		m = 1
	}
	return d <= relTol*m
}

func median(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
