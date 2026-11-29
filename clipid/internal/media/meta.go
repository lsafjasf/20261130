package media

import (
	"os"
	"regexp"
	"sort"
	"strings"
)

// Value is one extracted metadata field with the key that produced it.
type Value struct {
	Value string
	Key   string
}

// Sidecar holds identity fields recovered from one metadata file.
type Sidecar struct {
	Path      string
	Serials   []Value
	Dates     []Value
	Timecodes []Value
	KV        []Value // full normalized key/value dump
}

var (
	kvRE     = regexp.MustCompile(`(?i)["']?\s*([a-z0-9 _.:/\-]{3,40}?)\s*["']?\s*[:=]\s*["']?([^\n\r,}"']{2,80})["']?`)
	dateRE   = regexp.MustCompile(`\b(20\d{2})[-_/.]?([01]\d)[-_/.]?([0-3]\d)\b`)
	tcRE     = regexp.MustCompile(`\b\d{2}[:;]\d{2}[:;]\d{2}[:;.]\d{2,3}\b`)
	serName  = regexp.MustCompile(`(?i)^(.*(serial|camera[ _-]?id|cam[ _-]?id|device[ _-]?id|s/n).*)$`)
	dateName = regexp.MustCompile(`(?i)^(.*(date|shoot|record|creation).*)$`)
	tcName   = regexp.MustCompile(`(?i)^(.*(time[ _-]?code|start[ _-]?tc|tc).*)$`)
)

func normalizeKey(k string) string {
	k = strings.ToLower(strings.TrimSpace(k))
	var b strings.Builder
	for _, r := range k {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		default:
			b.WriteRune(' ')
		}
	}
	return strings.TrimSpace(b.String())
}

// ParseSidecar extracts identity fields from XML/JSON/CSV/TXT-like files.
// Delimiter-tolerant key scanning keeps this independent of schema flavors.
func ParseSidecar(path string) (Sidecar, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Sidecar{}, err
	}
	s := Sidecar{Path: path}
	text := string(raw)

	for _, m := range kvRE.FindAllStringSubmatch(text, -1) {
		key := normalizeKey(m[1])
		val := strings.TrimSpace(m[2])
		if key == "" || val == "" {
			continue
		}
		kv := Value{Value: val, Key: key}
		s.KV = append(s.KV, kv)
		switch {
		case serName.MatchString(key):
			s.Serials = append(s.Serials, kv)
		case dateName.MatchString(key):
			if NormalizeDate(val) != "" {
				s.Dates = append(s.Dates, Value{Value: NormalizeDate(val), Key: key})
			}
		case tcName.MatchString(key) && tcRE.MatchString(val):
			s.Timecodes = append(s.Timecodes, Value{Value: tcRE.FindString(val), Key: key})
		}
	}

	for _, d := range dateRE.FindAllString(text, -1) {
		if nd := NormalizeDate(d); nd != "" && !containsValue(s.Dates, nd) {
			s.Dates = append(s.Dates, Value{Value: nd, Key: "heuristic"})
		}
	}
	for _, tc := range tcRE.FindAllString(text, -1) {
		if !containsValue(s.Timecodes, tc) {
			s.Timecodes = append(s.Timecodes, Value{Value: tc, Key: "heuristic"})
		}
	}
	sort.SliceStable(s.KV, func(i, j int) bool { return s.KV[i].Key < s.KV[j].Key })
	return s, nil
}

func containsValue(vals []Value, v string) bool {
	for _, item := range vals {
		if item.Value == v {
			return true
		}
	}
	return false
}

var cleanDateRE = regexp.MustCompile(`[^0-9]`)

// NormalizeDate turns 2026-11-30 / 20261130 / 30-11-2026 into YYYYMMDD,
// returning "" when the digits do not form a plausible date.
func NormalizeDate(s string) string {
	digits := cleanDateRE.ReplaceAllString(s, "")
	if len(digits) == 8 {
		if strings.HasPrefix(digits, "20") {
			return validYMD(digits[0:4], digits[4:6], digits[6:8])
		}
		return validYMD(digits[4:8], digits[2:4], digits[0:2])
	}
	return ""
}

func validYMD(y, m, d string) string {
	mi, di := atoi(m), atoi(d)
	if mi < 1 || mi > 12 || di < 1 || di > 31 {
		return ""
	}
	return y + m + d
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		n = n*10 + int(r-'0')
	}
	return n
}

// TimecodeInName extracts a HH:MM:SS:FF timecode embedded in a file name.
func TimecodeInName(name string) string {
	if tc := tcRE.FindString(name); tc != "" {
		return tc
	}
	return ""
}
