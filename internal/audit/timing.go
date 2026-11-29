package audit

import "math"

// TimingConfig collects every frame-rate / shutter parameter involved in the
// physical-exposure reconstruction for one shot.
type TimingConfig struct {
	PlateFPS        float64
	PlateShutterDeg float64
	CGFPS           float64
	ConformFPS      float64
	ConformShutter  float64
	TargetFPS       float64
	FirstFrame      int
	FrameCount      int
}

// ExposureSeconds converts a shutter angle and frame rate into the physical
// integration time in seconds: (angle/360) / fps.
func ExposureSeconds(fps, shutterDeg float64) float64 {
	return (shutterDeg / 360.0) / fps
}

// RequiredShutterDeg returns the shutter angle at targetFPS that reproduces the
// given physical exposure time. Frame-rate changes make reusing the original
// angle physically wrong, so the angle must be recomputed.
func RequiredShutterDeg(exposureSeconds, targetFPS float64) float64 {
	return exposureSeconds * targetFPS * 360.0
}

// TimingSummary describes the physical mismatch between the delivered conform
// and the on-set plate exposure.
type TimingSummary struct {
	PlateExposureSec   float64
	ConformExposureSec float64
	TargetExposureSec  float64
	RequiredShutterDeg float64
	OvershutterFactor  float64
	PhysicalMismatch   bool
}

func (c TimingConfig) Summarize() TimingSummary {
	plate := ExposureSeconds(c.PlateFPS, c.PlateShutterDeg)
	conform := ExposureSeconds(c.ConformFPS, c.ConformShutter)
	required := RequiredShutterDeg(plate, c.TargetFPS)
	target := ExposureSeconds(c.TargetFPS, required)
	return TimingSummary{
		PlateExposureSec:   plate,
		ConformExposureSec: conform,
		TargetExposureSec:  target,
		RequiredShutterDeg: required,
		OvershutterFactor:  conform / plate,
		PhysicalMismatch:   math.Abs(conform-plate) > 1e-12,
	}
}

// Sample is one high-frame-rate CG point sample that overlaps a target frame's
// exposure interval. Weight is the normalized overlap length, so the full set
// of weights integrates to coverage_fraction.
type Sample struct {
	Frame          int     `json:"frame"`
	CenterSeconds  float64 `json:"center_seconds"`
	SourceStart    float64 `json:"source_start"`
	SourceEnd      float64 `json:"source_end"`
	OverlapSeconds float64 `json:"overlap_seconds"`
	Weight         float64 `json:"weight"`
}

// Kernel is the per-frame exposure interval and the weighted CG samples that
// reconstruct it.
type Kernel struct {
	Frame            int      `json:"frame"`
	Start            float64  `json:"-"`
	End              float64  `json:"-"`
	DurationSeconds  float64  `json:"-"`
	ShutterDeg       float64  `json:"-"`
	Samples          []Sample `json:"samples"`
	CoverageFraction float64  `json:"coverage_fraction"`
}

// frameCenterSeconds returns the center time of an output frame. Both time
// bases use half-period centers: output frame FirstFrame+i centers at
// (i+0.5)/TargetFPS, and CG sample n centers at (n-0.5)/CGFPS.
func (c TimingConfig) frameCenterSeconds(frame int) float64 {
	return (float64(frame-c.FirstFrame) + 0.5) / c.TargetFPS
}

// cgFrameCenter returns the center time of a 1-based CG point-sample frame.
func (c TimingConfig) cgFrameCenter(frame int) float64 {
	return (float64(frame) - 0.5) / c.CGFPS
}

// BuildKernel reconstructs the shutter weights for one target frame by
// intersecting its physical exposure interval with every CG sample bin.
func (c TimingConfig) BuildKernel(frame int, exposureSec, shutterDeg float64) Kernel {
	center := c.frameCenterSeconds(frame)
	start := center - exposureSec/2.0
	end := center + exposureSec/2.0

	bin := 1.0 / c.CGFPS
	first := int(math.Floor((start-bin/2.0)/bin)) - 1
	last := int(math.Ceil((end+bin/2.0)/bin)) + 1

	samples := make([]Sample, 0, last-first+1)
	coverage := 0.0
	for n := first; n <= last; n++ {
		cCenter := c.cgFrameCenter(n)
		srcStart := cCenter - bin/2.0
		srcEnd := cCenter + bin/2.0
		overlap := math.Min(end, srcEnd) - math.Max(start, srcStart)
		// Ignore bins that only touch the window at floating-point noise level.
		if overlap <= bin*1e-9 {
			continue
		}
		coverage += overlap
		samples = append(samples, Sample{
			Frame:          n,
			CenterSeconds:  cCenter,
			SourceStart:    srcStart,
			SourceEnd:      srcEnd,
			OverlapSeconds: overlap,
			Weight:         overlap / exposureSec,
		})
	}

	return Kernel{
		Frame:            frame,
		Start:            start,
		End:              end,
		DurationSeconds:  exposureSec,
		ShutterDeg:       shutterDeg,
		Samples:          samples,
		CoverageFraction: coverage / exposureSec,
	}
}

// BuildKernels reconstructs every target frame in the configured range.
func (c TimingConfig) BuildKernels(exposureSec, shutterDeg float64) []Kernel {
	kernels := make([]Kernel, 0, c.FrameCount)
	for i := 0; i < c.FrameCount; i++ {
		kernels = append(kernels, c.BuildKernel(c.FirstFrame+i, exposureSec, shutterDeg))
	}
	return kernels
}
