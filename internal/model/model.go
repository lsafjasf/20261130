package model

// IMUSample is one roll-angle observation from the stabilizer clock.
type IMUSample struct {
	TimeNS  int64
	RollDeg float64
}

// Frame is one real, decoded video frame. ScanoutNS is the time at which the
// frame's final scanline was read out, in the video clock.
type Frame struct {
	Index         int
	PTSNS         int64
	ExposureNS    int64
	ReadoutNS     int64
	ScanoutNS     int64
	HorizonDeg    float64
	GapBefore     bool
	DroppedBefore int
}

// Mapping maps a video-clock timestamp to the IMU clock.
type Mapping struct {
	VideoAnchorNS int64
	IMUAtAnchorNS int64
	Scale         float64
	Correlation   float64
	FitPoints     int
	Mode          string
}

// MappedFrame joins a frame, its scanout time on the IMU clock, and the
// interpolated stabilizer roll at that time.
type MappedFrame struct {
	Frame
	ScanoutIMUNS int64
	IMURollDeg   float64
	IMUGapNS     int64
	Valid        bool
}

// Row is the per-frame analysis result.
type Row struct {
	MappedFrame
	RawErrorDeg        float64
	DriftDeg           float64
	CorrectedRollDeg   float64
	CalibratedErrorDeg float64
	RealMotionDeg      float64
}
