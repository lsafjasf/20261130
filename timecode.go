package reanchor

import (
	"fmt"
	"strconv"
	"strings"
)

// Frame is the internal time unit: an integer frame count on the timeline.
// Frame-accurate integer math avoids floating point drift while the editor
// moves and trims scenes.
type Frame int64

// FormatTimecode renders a frame count as HH:MM:SS:FF (non-drop-frame).
func FormatTimecode(f Frame, fps int) string {
	if fps <= 0 {
		fps = 25
	}
	negative := f < 0
	total := int64(f)
	if negative {
		total = -total
	}
	frames := total % int64(fps)
	seconds := total / int64(fps)
	s := seconds % 60
	m := (seconds / 60) % 60
	h := seconds / 3600
	sign := ""
	if negative {
		sign = "-"
	}
	return fmt.Sprintf("%s%02d:%02d:%02d:%02d", sign, h, m, s, frames)
}

// ParseTimecode accepts either a bare frame count ("1250") or a
// HH:MM:SS:FF timecode. Only non-drop-frame timecodes are supported.
func ParseTimecode(value string, fps int) (Frame, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, fmt.Errorf("empty timecode")
	}
	if fps <= 0 {
		fps = 25
	}
	if !strings.Contains(value, ":") {
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse frame count %q: %w", value, err)
		}
		return Frame(n), nil
	}
	parts := strings.Split(value, ":")
	if len(parts) != 4 {
		return 0, fmt.Errorf("timecode %q must be HH:MM:SS:FF", value)
	}
	numbers := make([]int64, 4)
	for i, part := range parts {
		n, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("timecode %q segment %d: %w", value, i, err)
		}
		numbers[i] = n
	}
	h, m, s, f := numbers[0], numbers[1], numbers[2], numbers[3]
	if m >= 60 || s >= 60 || f >= int64(fps) {
		return 0, fmt.Errorf("timecode %q out of range for %d fps", value, fps)
	}
	return Frame(((h*60+m)*60+s)*int64(fps) + f), nil
}
