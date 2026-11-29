package input

import (
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"os"
	"strconv"
	"strings"
)

type table struct {
	header     []string
	rows       [][]string
	headerless bool
}

func readTable(path string) (*table, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	first, err := r.Read()
	if err == io.EOF {
		return nil, fmt.Errorf("%s: empty CSV", path)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for i := range first {
		first[i] = strings.TrimSpace(strings.TrimPrefix(first[i], "\ufeff"))
	}

	t := &table{header: first}
	if !looksNumeric(first) {
		t.header = lowerHeader(first)
	} else {
		t.headerless = true
		t.rows = append(t.rows, first)
	}
	var line int
	for {
		line++
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("%s:%d: %w", path, line+1, err)
		}
		if len(rec) == 0 || (len(rec) == 1 && strings.TrimSpace(rec[0]) == "") {
			continue
		}
		for len(rec) < len(t.header) {
			rec = append(rec, "")
		}
		t.rows = append(t.rows, rec)
	}
	if len(t.rows) == 0 {
		return nil, fmt.Errorf("%s: no data rows", path)
	}
	return t, nil
}

func looksNumeric(rec []string) bool {
	if len(rec) == 0 {
		return false
	}
	_, err := parseNumber(rec[0])
	return err == nil
}

func lowerHeader(h []string) []string {
	out := make([]string, len(h))
	for i, v := range h {
		out[i] = strings.ToLower(strings.TrimSpace(v))
	}
	return out
}

func (t *table) col(names ...string) int {
	for _, want := range names {
		want = strings.ToLower(want)
		for i, got := range t.header {
			if strings.TrimSpace(got) == want {
				return i
			}
		}
	}
	return -1
}

func (t *table) hasHeader() bool {
	return !t.headerless
}

func (t *table) value(row []string, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return strings.TrimSpace(row[col])
}

func parseNumber(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty number")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
		return 0, fmt.Errorf("invalid number %q", s)
	}
	return v, nil
}

func parseFloatCell(s, name string, row int) (float64, error) {
	v, err := parseNumber(s)
	if err != nil {
		return 0, fmt.Errorf("row %d: %s: %w", row+1, name, err)
	}
	return v, nil
}

func parseIntCell(s, name string, row int) (int64, error) {
	s = strings.TrimSpace(s)
	v, err := strconv.ParseInt(s, 10, 64)
	if err == nil {
		return v, nil
	}
	f, ferr := parseNumber(s)
	if ferr != nil {
		return 0, fmt.Errorf("row %d: %s: %w", row+1, name, err)
	}
	return int64(math.Round(f)), nil
}

func parseTimeCell(s string, isSeconds bool, row int, name string) (int64, error) {
	if !isSeconds {
		return parseIntCell(s, name, row)
	}
	f, err := parseNumber(s)
	if err != nil {
		return 0, fmt.Errorf("row %d: %s: %w", row+1, name, err)
	}
	if math.Abs(f) > 9.0e9 {
		return 0, fmt.Errorf("row %d: %s looks like nanoseconds, not seconds", row+1, name)
	}
	return int64(math.Round(f * 1e9)), nil
}

func pickTimeColumn(t *table) (int, bool, string) {
	if c := t.col("timestamp_ns", "time_ns", "t_ns", "scanout_ns", "pts_ns"); c >= 0 {
		return c, false, t.header[c]
	}
	if c := t.col("timestamp_s", "time_s", "t_s", "timestamp_sec", "time_sec"); c >= 0 {
		return c, true, t.header[c]
	}
	if c := t.col("timestamp", "time", "t"); c >= 0 {
		return c, true, t.header[c]
	}
	return -1, false, ""
}
