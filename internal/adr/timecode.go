package adr

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Rate is an exact rational frame rate, for example 24000/1001.
type Rate struct {
	Num int64
	Den int64
}

func ParseRate(s string) (Rate, error) {
	s = strings.TrimSpace(s)
	switch s {
	case "23.976", "23.98", "23.9760":
		return Rate{24000, 1001}, nil
	case "29.97", "29.970":
		return Rate{30000, 1001}, nil
	case "59.94", "59.940":
		return Rate{60000, 1001}, nil
	}
	if i := strings.IndexByte(s, '/'); i >= 0 {
		num, err := strconv.ParseInt(strings.TrimSpace(s[:i]), 10, 64)
		if err != nil {
			return Rate{}, fmt.Errorf("invalid fps numerator %q", s)
		}
		den, err := strconv.ParseInt(strings.TrimSpace(s[i+1:]), 10, 64)
		if err != nil || den == 0 {
			return Rate{}, fmt.Errorf("invalid fps denominator %q", s)
		}
		if num <= 0 || den <= 0 {
			return Rate{}, fmt.Errorf("fps must be positive, got %q", s)
		}
		return reduceRate(num, den), nil
	}
	if strings.Contains(s, ".") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil || f <= 0 {
			return Rate{}, fmt.Errorf("invalid fps %q", s)
		}
		den := int64(1)
		for _, r := range s {
			if r == '.' {
				continue
			}
			if r < '0' || r > '9' {
				return Rate{}, fmt.Errorf("invalid fps %q", s)
			}
		}
		frac := s[strings.IndexByte(s, '.')+1:]
		for range frac {
			den *= 10
		}
		num := int64(math.Round(f * float64(den)))
		return reduceRate(num, den), nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n <= 0 {
		return Rate{}, fmt.Errorf("invalid fps %q", s)
	}
	return Rate{n, 1}, nil
}

func (r Rate) Float() float64 {
	return float64(r.Num) / float64(r.Den)
}

func (r Rate) Nominal() int64 {
	return int64(math.Round(r.Float()))
}

func (r Rate) String() string {
	if r.Den == 1 {
		return strconv.FormatInt(r.Num, 10)
	}
	if r.Den == 1001 {
		switch r.Num {
		case 24000:
			return "23.976"
		case 30000:
			return "29.97"
		case 60000:
			return "59.94"
		}
	}
	return fmt.Sprintf("%d/%d", r.Num, r.Den)
}

func reduceRate(num, den int64) Rate {
	g := gcd(num, den)
	return Rate{Num: num / g, Den: den / g}
}

func gcd(a, b int64) int64 {
	for b != 0 {
		a, b = b, a%b
	}
	if a < 0 {
		return -a
	}
	return a
}

func (r Rate) SupportsDrop() bool {
	n := r.Nominal()
	return r.Den == 1001 && (n == 30 || n == 60)
}

// ParseMark converts a time mark to a frame index. A plain integer or a
// trailing "f" means frames. Timecode with a semicolon is drop-frame.
func ParseMark(m Mark, rate Rate) (int64, error) {
	s := strings.TrimSpace(string(m))
	if s == "" {
		return 0, fmt.Errorf("empty time mark")
	}
	if !strings.ContainsAny(s, ":;.") {
		s = strings.TrimSuffix(strings.ToLower(s), "f")
		frame, err := strconv.ParseInt(s, 10, 64)
		if err != nil || frame < 0 {
			return 0, fmt.Errorf("invalid frame mark %q", string(m))
		}
		return frame, nil
	}

	drop := strings.Contains(s, ";")
	s = strings.ReplaceAll(s, ";", ":")
	parts := strings.Split(s, ":")
	if len(parts) != 3 && len(parts) != 4 {
		return 0, fmt.Errorf("invalid timecode %q", string(m))
	}
	hour, err := parsePart(parts[0])
	if err != nil {
		return 0, fmt.Errorf("invalid timecode %q", string(m))
	}
	minute, err := parsePart(parts[1])
	if err != nil || minute >= 60 {
		return 0, fmt.Errorf("invalid timecode %q", string(m))
	}
	nominal := rate.Nominal()

	if len(parts) == 3 {
		secText := parts[2]
		if strings.Contains(secText, ".") {
			sec, err := strconv.ParseFloat(secText, 64)
			if err != nil || sec < 0 || sec >= 60 {
				return 0, fmt.Errorf("invalid timecode %q", string(m))
			}
			total := float64(hour*3600+minute*60) + sec
			return int64(math.Round(total * rate.Float())), nil
		}
		sec, err := parsePart(secText)
		if err != nil || sec >= 60 {
			return 0, fmt.Errorf("invalid timecode %q", string(m))
		}
		return (hour*3600 + minute*60 + sec) * nominal, nil
	}

	sec, err := parsePart(parts[2])
	if err != nil || sec >= 60 {
		return 0, fmt.Errorf("invalid timecode %q", string(m))
	}
	frame, err := parsePart(parts[3])
	if err != nil || frame >= nominal {
		return 0, fmt.Errorf("invalid frame field in %q (fps %.3f)", string(m), rate.Float())
	}
	if !drop {
		return (hour*3600+minute*60+sec)*nominal + frame, nil
	}
	if !rate.SupportsDrop() {
		return 0, fmt.Errorf("drop-frame timecode %q requires 29.97 or 59.94 fps", string(m))
	}
	dropped := dropCount(nominal)
	totalMinutes := hour*60 + minute
	if sec == 0 && minute%10 != 0 && frame < dropped {
		return 0, fmt.Errorf("drop-frame timecode %q is not a valid label", string(m))
	}
	return (hour*3600+minute*60+sec)*nominal + frame -
		dropped*(totalMinutes-totalMinutes/10), nil
}

func parsePart(s string) (int64, error) {
	if s == "" {
		return 0, fmt.Errorf("empty field")
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("non-numeric field")
		}
	}
	return strconv.ParseInt(s, 10, 64)
}

func dropCount(nominal int64) int64 {
	if nominal == 60 {
		return 4
	}
	return 2
}

// FormatFrame renders a frame as NDF or DF timecode.
func FormatFrame(frame int64, rate Rate, drop bool) string {
	nominal := rate.Nominal()
	if frame < 0 {
		frame = 0
	}
	if drop && rate.SupportsDrop() {
		dropped := dropCount(nominal)
		per10 := nominal*600 - dropped*9
		perMin := nominal*60 - dropped
		ten, rest := frame/per10, frame%per10
		if rest >= dropped {
			frame += dropped*9*ten + dropped*((rest-dropped)/perMin)
		} else {
			frame += dropped * 9 * ten
		}
		ff := frame % nominal
		sec := (frame / nominal) % 60
		min := (frame / (nominal * 60)) % 60
		hour := frame / (nominal * 3600)
		return fmt.Sprintf("%02d:%02d:%02d;%02d", hour, min, sec, ff)
	}
	ff := frame % nominal
	sec := (frame / nominal) % 60
	min := (frame / (nominal * 60)) % 60
	hour := frame / (nominal * 3600)
	return fmt.Sprintf("%02d:%02d:%02d:%02d", hour, min, sec, ff)
}

// Span is a half-open frame interval [Start, End).
type Span struct {
	Start int64
	End   int64
}

func (s Span) Len() int64 {
	if s.End <= s.Start {
		return 0
	}
	return s.End - s.Start
}

func Intersect(a, b Span) Span {
	start := a.Start
	if b.Start > start {
		start = b.Start
	}
	end := a.End
	if b.End < end {
		end = b.End
	}
	if end < start {
		end = start
	}
	return Span{Start: start, End: end}
}

// UnionLen returns the covered frame count after merging overlapping spans.
func UnionLen(spans []Span) int64 {
	if len(spans) == 0 {
		return 0
	}
	sorted := append([]Span(nil), spans...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j].Start < sorted[j-1].Start; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	total := int64(0)
	cur := sorted[0]
	for _, s := range sorted[1:] {
		if s.Start > cur.End {
			total += cur.Len()
			cur = s
			continue
		}
		if s.End > cur.End {
			cur.End = s.End
		}
	}
	total += cur.Len()
	return total
}

func framesToSeconds(frames int64, rate Rate) float64 {
	return float64(frames) * float64(rate.Den) / float64(rate.Num)
}
