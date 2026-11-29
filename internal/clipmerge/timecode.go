package clipmerge

import (
	"fmt"
	"strconv"
	"strings"
)

// Timebase represents an exact rational frame rate.
type Timebase struct {
	Num     int64
	Den     int64
	Nominal int64
}

func ParseFrameRate(s string) (Timebase, error) {
	parts := strings.Split(strings.TrimSpace(s), "/")
	if len(parts) != 2 {
		return Timebase{}, fmt.Errorf("frame_rate %q: want NUM/DEN", s)
	}
	num, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || num <= 0 {
		return Timebase{}, fmt.Errorf("frame_rate %q: invalid numerator", s)
	}
	den, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || den <= 0 {
		return Timebase{}, fmt.Errorf("frame_rate %q: invalid denominator", s)
	}
	nominal := (num + den/2) / den
	if nominal < 1 || nominal > 99 {
		return Timebase{}, fmt.Errorf("frame_rate %q: unsupported nominal rate %d", s, nominal)
	}
	g := gcd(num, den)
	return Timebase{Num: num / g, Den: den / g, Nominal: nominal}, nil
}

func (tb Timebase) String() string {
	return fmt.Sprintf("%d/%d", tb.Num, tb.Den)
}

func (tb Timebase) dropSupported() bool {
	return (tb.Num == 30000 && tb.Den == 1001 && tb.Nominal == 30) ||
		(tb.Num == 60000 && tb.Den == 1001 && tb.Nominal == 60)
}

func (tb Timebase) dropCount() int64 {
	if tb.Nominal == 60 {
		return 4
	}
	return 2
}

func (tb Timebase) framesPerDay(drop bool) int64 {
	if !drop {
		return tb.Nominal * 24 * 60 * 60
	}
	return divRound(86400*tb.Num, tb.Den)
}

// Timecode is an actual, zero-based frame count. Drop is preserved so output
// can use the same notation as the source.
type Timecode struct {
	Frames int64
	Drop   bool
}

func ParseTimecode(s string, tb Timebase) (Timecode, error) {
	s = strings.TrimSpace(s)
	if len(s) != 11 || s[2] != ':' || s[5] != ':' ||
		(s[8] != ':' && s[8] != ';') {
		return Timecode{}, fmt.Errorf("timecode %q: want HH:MM:SS:FF or HH:MM:SS;FF", s)
	}
	field := func(start int) (int64, error) {
		return strconv.ParseInt(s[start:start+2], 10, 64)
	}
	hh, err1 := field(0)
	mm, err2 := field(3)
	ss, err3 := field(6)
	ff, err4 := field(9)
	if err := firstErr(err1, err2, err3, err4); err != nil {
		return Timecode{}, fmt.Errorf("timecode %q: %w", s, err)
	}
	if hh > 23 || mm > 59 || ss > 59 || ff >= tb.Nominal {
		return Timecode{}, fmt.Errorf("timecode %q: field out of range for %d fps", s, tb.Nominal)
	}
	drop := s[8] == ';'
	if drop && !tb.dropSupported() {
		return Timecode{}, fmt.Errorf("timecode %q: drop-frame notation is unsupported at %s", s, tb.String())
	}
	if !drop {
		frames := ((hh*60+mm)*60+ss)*tb.Nominal + ff
		return Timecode{Frames: frames}, nil
	}
	if ss == 0 && mm%10 != 0 && ff < tb.dropCount() {
		return Timecode{}, fmt.Errorf("timecode %q: invalid dropped-frame label", s)
	}
	minutes := hh*60 + mm
	frames := ((hh*60+mm)*60+ss)*tb.Nominal + ff -
		tb.dropCount()*(minutes-minutes/10)
	return Timecode{Frames: frames, Drop: true}, nil
}

// FormatTimecode converts an actual frame count to SMPTE notation. Values
// outside one day wrap at midnight.
func FormatTimecode(frame int64, tb Timebase, drop bool) string {
	day := tb.framesPerDay(drop)
	frame = mod(frame, day)
	if drop {
		frame = dropToLabel(frame, tb)
	}
	ff := frame % tb.Nominal
	seconds := frame / tb.Nominal
	ss := seconds % 60
	minutes := seconds / 60
	mm := minutes % 60
	hh := minutes / 60
	sep := byte(':')
	if drop {
		sep = ';'
	}
	return fmt.Sprintf("%02d:%02d:%02d%c%02d", hh, mm, ss, sep, ff)
}

func dropToLabel(actual int64, tb Timebase) int64 {
	drop := tb.dropCount()
	framesPer10Minutes := tb.Nominal*600 - 9*drop
	tenMinuteBlocks := actual / framesPer10Minutes
	remainder := actual % framesPer10Minutes
	label := actual + tenMinuteBlocks*9*drop
	if remainder >= tb.Nominal*60 {
		label += drop * ((remainder-tb.Nominal*60)/(tb.Nominal*60-drop) + 1)
	}
	return label
}

func alignFrame(raw, reference, day int64) int64 {
	for raw-reference > day/2 {
		raw -= day
	}
	for reference-raw > day/2 {
		raw += day
	}
	return raw
}

func mod(v, m int64) int64 {
	r := v % m
	if r < 0 {
		r += m
	}
	return r
}

func divRound(n, d int64) int64 {
	if n >= 0 {
		return (n + d/2) / d
	}
	return -((-n + d/2) / d)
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

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
