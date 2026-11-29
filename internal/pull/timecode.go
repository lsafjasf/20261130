package pull

import (
	"fmt"
	"math"
)

// Timecode renders non-drop-frame timecode. Frame rates are rounded to their
// nominal integer rate; this tool targets integer-rate production formats.
func Timecode(frame int64, fps float64) string {
	rate := int64(math.Round(fps))
	if rate < 1 {
		rate = 1
	}
	sign := ""
	if frame < 0 {
		sign = "-"
		frame = -frame
	}
	frames := frame % rate
	totalSeconds := frame / rate
	seconds := totalSeconds % 60
	minutes := (totalSeconds / 60) % 60
	hours := totalSeconds / 3600
	return fmt.Sprintf("%s%02d:%02d:%02d:%02d", sign, hours, minutes, seconds, frames)
}

func secondsAtFrame(frame int64, fps float64) float64 {
	return float64(frame) / fps
}
