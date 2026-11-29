package pull

import (
	"fmt"
	"math"
)

const (
	SchemaVersion = 1
	frameEpsilon  = 1e-7
)

// Generate validates a manifest and produces frame-accurate timeline and pull
// reports. It never silently rounds away a source frame that falls inside a
// timeline frame interval.
func Generate(manifest Manifest) (Report, error) {
	if !validRate(manifest.TimelineFPS) {
		return Report{}, fmt.Errorf("timeline_fps must be a finite number greater than zero")
	}
	if len(manifest.Shots) == 0 {
		return Report{}, fmt.Errorf("at least one shot is required")
	}

	report := Report{
		SchemaVersion: SchemaVersion,
		TimelineFPS:   manifest.TimelineFPS,
		Shots:         make([]ShotReport, 0, len(manifest.Shots)),
	}
	seenIDs := make(map[string]struct{}, len(manifest.Shots))
	for i, shot := range manifest.Shots {
		if shot.ID == "" {
			return Report{}, fmt.Errorf("shots[%d].id is required", i)
		}
		if _, exists := seenIDs[shot.ID]; exists {
			return Report{}, fmt.Errorf("shot id %q is duplicated", shot.ID)
		}
		seenIDs[shot.ID] = struct{}{}

		shotReport, err := generateShot(shot, manifest.TimelineFPS)
		if err != nil {
			return Report{}, fmt.Errorf("shot %s: %w", shot.ID, err)
		}
		report.Shots = append(report.Shots, shotReport)
		report.Warnings = append(report.Warnings, shotReport.Warnings...)
	}
	return report, nil
}

func generateShot(shot Shot, timelineFPS float64) (ShotReport, error) {
	if !validRate(shot.Source.FPS) {
		return ShotReport{}, fmt.Errorf("source.fps must be a finite number greater than zero")
	}
	if shot.Source.StartFrame < 0 {
		return ShotReport{}, fmt.Errorf("source.start_frame must be zero or greater")
	}
	if shot.Source.FrameCount < 0 {
		return ShotReport{}, fmt.Errorf("source.frame_count cannot be negative")
	}
	if shot.Timeline.StartFrame > shot.Timeline.EndFrame {
		return ShotReport{}, fmt.Errorf("timeline.start_frame must not be after timeline.end_frame")
	}

	curve, err := NewCurve(shot.SpeedCurve)
	if err != nil {
		return ShotReport{}, err
	}
	m := mapper{
		timelineFPS:   timelineFPS,
		sourceFPS:     shot.Source.FPS,
		sourceStart:   shot.Source.StartFrame,
		sourceEnd:     sourceEndExclusive(shot.Source),
		timelineStart: shot.Timeline.StartFrame,
		timelineEnd:   shot.Timeline.EndFrame,
		curve:         curve,
	}

	if err := m.validateRange(); err != nil {
		return ShotReport{}, err
	}
	keys, err := m.mapMustKeep(shot.MustKeep)
	if err != nil {
		return ShotReport{}, err
	}
	speedCurve := curve.Points()
	if len(shot.SpeedCurve) == 0 {
		speedCurve = []SpeedPoint{{Frame: float64(shot.Timeline.StartFrame), Speed: 1}}
	}

	out := ShotReport{
		ShotID:             shot.ID,
		TimelineFPS:        timelineFPS,
		SourceFile:         shot.Source.File,
		SourceFPS:          shot.Source.FPS,
		SourceStartFrame:   shot.Source.StartFrame,
		SourceFrameCount:   shot.Source.FrameCount,
		TimelineStartFrame: shot.Timeline.StartFrame,
		TimelineEndFrame:   shot.Timeline.EndFrame,
		SpeedCurve:         speedCurve,
		Frames:             make([]FrameRow, 0, shot.Timeline.EndFrame-shot.Timeline.StartFrame+1),
	}

	for frame := shot.Timeline.StartFrame; frame <= shot.Timeline.EndFrame; frame++ {
		row := m.frameRow(frame, keys)
		out.Frames = append(out.Frames, row)
		if row.Equivalent {
			out.Summary.EquivalentMappings++
		} else {
			out.Summary.NonEquivalentMappings++
		}
	}
	out.MustKeep = keys
	out.PullFrames = m.pullFrames(keys)
	out.Summary.TimelineFrames = len(out.Frames)
	out.Summary.SourceFramesToPull = len(out.PullFrames)
	out.Summary.MustKeepFrames = len(keys)
	for _, key := range keys {
		if key.Equivalent {
			out.Summary.MustKeepEquivalent++
			if key.ExactBoundary {
				out.Summary.MustKeepExactBoundary++
			} else {
				out.Summary.MustKeepSampledMid++
			}
		} else {
			out.Summary.MustKeepNonEquivalent++
		}
	}
	out.Warnings = buildWarnings(out)
	return out, nil
}

type mapper struct {
	timelineFPS   float64
	sourceFPS     float64
	sourceStart   int64
	sourceEnd     int64
	timelineStart int64
	timelineEnd   int64
	curve         *Curve
}

func validRate(rate float64) bool {
	return rate > 0 && !math.IsNaN(rate) && !math.IsInf(rate, 0)
}

func sourceEndExclusive(source Source) int64 {
	if source.FrameCount == 0 {
		return 0
	}
	return source.StartFrame + source.FrameCount
}

// Position returns the continuous absolute source frame at a timeline frame.
func (m mapper) Position(timelineFrame float64) float64 {
	framesPerTimeline := m.sourceFPS / m.timelineFPS
	integral := m.curve.Integral(float64(m.timelineStart), timelineFrame)
	return float64(m.sourceStart) + integral*framesPerTimeline
}

func (m mapper) validateRange() error {
	startPosition := m.Position(float64(m.timelineStart))
	endPosition := m.Position(float64(m.timelineEnd) + 1)
	if math.Abs(startPosition-float64(m.sourceStart)) > frameEpsilon {
		return fmt.Errorf("timeline start maps to source frame %.6f, expected %.6f", startPosition, float64(m.sourceStart))
	}
	if m.sourceEnd > 0 && endPosition > float64(m.sourceEnd)+frameEpsilon {
		return fmt.Errorf(
			"timeline range needs source through frame %.6f, but source frame_count ends at %d",
			endPosition, m.sourceEnd,
		)
	}
	return nil
}

func (m mapper) Inverse(sourceFrame float64) float64 {
	lo := float64(m.timelineStart)
	hi := float64(m.timelineEnd) + 1
	for i := 0; i < 80; i++ {
		mid := (lo + hi) * 0.5
		if m.Position(mid) < sourceFrame {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) * 0.5
}
