package align

import (
	"math"

	"horizoncal/internal/model"
)

// MapFrames maps every real frame scanout to the IMU clock. No synthetic rows
// are inserted for dropped frames.
func MapFrames(m model.Mapping, imu []model.IMUSample, frames []model.Frame) []model.MappedFrame {
	out := make([]model.MappedFrame, len(frames))
	for i, f := range frames {
		delta := f.ScanoutNS - m.VideoAnchorNS
		tNS := m.IMUAtAnchorNS + int64(math.Round(m.Scale*float64(delta)))
		roll, gap, ok := RollAt(imu, tNS)
		out[i] = model.MappedFrame{
			Frame:        f,
			ScanoutIMUNS: tNS,
			IMURollDeg:   roll,
			IMUGapNS:     gap,
			Valid:        ok,
		}
	}
	return out
}

func MapTime(m model.Mapping, videoNS int64) int64 {
	return m.IMUAtAnchorNS + int64(math.Round(m.Scale*float64(videoNS-m.VideoAnchorNS)))
}
