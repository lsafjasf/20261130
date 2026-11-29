package pull

import (
	"fmt"
	"math"
	"sort"
)

const integrationEpsilon = 1e-9

// Curve is a piecewise-linear playback-speed curve in timeline-frame space.
// The integral of speed over timeline frames, multiplied by source FPS and
// divided by timeline FPS, gives elapsed source frames.
type Curve struct {
	points []SpeedPoint
}

func NewCurve(points []SpeedPoint) (*Curve, error) {
	normalized := append([]SpeedPoint(nil), points...)
	if len(normalized) == 0 {
		normalized = []SpeedPoint{{Frame: 0, Speed: 1}}
	}
	sort.Slice(normalized, func(i, j int) bool {
		return normalized[i].Frame < normalized[j].Frame
	})
	for i, point := range normalized {
		if math.IsNaN(point.Frame) || math.IsInf(point.Frame, 0) {
			return nil, fmt.Errorf("speed point %d has invalid frame %v", i, point.Frame)
		}
		if math.IsNaN(point.Speed) || math.IsInf(point.Speed, 0) || point.Speed <= 0 {
			return nil, fmt.Errorf("speed point %d must have a finite speed greater than zero", i)
		}
		if i > 0 && point.Frame == normalized[i-1].Frame {
			return nil, fmt.Errorf("speed curve has duplicate frame %v", point.Frame)
		}
	}
	return &Curve{points: normalized}, nil
}

func (c *Curve) Points() []SpeedPoint {
	return append([]SpeedPoint(nil), c.points...)
}

// SpeedAt returns the linearly interpolated speed and clamps to the first or
// last control point outside the authored range.
func (c *Curve) SpeedAt(frame float64) float64 {
	if len(c.points) == 1 || frame <= c.points[0].Frame {
		return c.points[0].Speed
	}
	last := len(c.points) - 1
	if frame >= c.points[last].Frame {
		return c.points[last].Speed
	}
	for i := 1; i < len(c.points); i++ {
		right := c.points[i]
		if frame > right.Frame {
			continue
		}
		left := c.points[i-1]
		t := (frame - left.Frame) / (right.Frame - left.Frame)
		return left.Speed + t*(right.Speed-left.Speed)
	}
	return c.points[last].Speed
}

// Integral returns the exact integral of the piecewise-linear curve from
// startFrame to endFrame. Outside authored points, endpoint speed is extended.
func (c *Curve) Integral(startFrame, endFrame float64) float64 {
	if endFrame <= startFrame {
		return 0
	}
	if len(c.points) == 1 {
		return c.points[0].Speed * (endFrame - startFrame)
	}

	var total float64
	cursor := startFrame
	speed := c.SpeedAt(cursor)
	for _, point := range c.points {
		if point.Frame <= startFrame {
			continue
		}
		if point.Frame >= endFrame {
			break
		}
		total += (speed + point.Speed) * 0.5 * (point.Frame - cursor)
		cursor = point.Frame
		speed = point.Speed
	}
	total += (speed + c.SpeedAt(endFrame)) * 0.5 * (endFrame - cursor)
	return total
}
