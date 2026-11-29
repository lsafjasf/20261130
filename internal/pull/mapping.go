package pull

import (
	"fmt"
	"math"
	"sort"
)

func (m mapper) frameRow(frame int64, keys []KeyReport) FrameRow {
	position := m.Position(float64(frame))
	nextPosition := m.Position(float64(frame) + 1)
	start := floorFrame(position)
	endExclusive := ceilFrame(nextPosition)
	if endExclusive <= start {
		endExclusive = start + 1
	}
	if start < m.sourceStart {
		start = m.sourceStart
	}
	if m.sourceEnd > 0 && endExclusive > m.sourceEnd {
		endExclusive = m.sourceEnd
	}
	count := int(endExclusive - start)
	if count < 1 {
		count = 1
		endExclusive = start + 1
	}

	sourceFrame := floorFrame(position)
	if sourceFrame < start {
		sourceFrame = start
	}
	if sourceFrame >= endExclusive {
		sourceFrame = endExclusive - 1
	}

	row := FrameRow{
		TimelineFrame:    frame,
		TimelineTimecode: Timecode(frame, m.timelineFPS),
		TimelineSeconds:  secondsAtFrame(frame, m.timelineFPS),
		SourcePosition:   position,
		SourceFrame:      sourceFrame,
		SourceTimecode:   Timecode(sourceFrame, m.sourceFPS),
		SourcePhase:      sourcePhase(position),
		PlaybackSpeed:    m.curve.SpeedAt(float64(frame)),
		SourceWindow: SourceWindow{
			StartInclusive: start,
			EndInclusive:   endExclusive - 1,
			FrameCount:     count,
		},
		Equivalent: count == 1,
	}
	if row.Equivalent {
		row.Mapping = "exact"
	} else {
		row.Mapping = "non_equivalent"
		row.Reasons = append(row.Reasons, fmt.Sprintf(
			"timeline interval covers %d source frames; one timeline-rate sample cannot preserve all of them",
			count,
		))
	}

	for _, key := range keys {
		if key.SourceFrame >= start && key.SourceFrame <= row.SourceWindow.EndInclusive {
			row.MustKeepFrames = append(row.MustKeepFrames, key.SourceFrame)
		}
	}
	return row
}

func (m mapper) mapMustKeep(markers []MustKeep) ([]KeyReport, error) {
	keys := make([]KeyReport, 0, len(markers))
	seen := make(map[int64]struct{}, len(markers))
	for i, marker := range markers {
		sourceFrame, err := m.resolveMarker(marker)
		if err != nil {
			return nil, fmt.Errorf("must_keep[%d]: %w", i, err)
		}
		if _, exists := seen[sourceFrame]; exists {
			return nil, fmt.Errorf("must_keep[%d]: source frame %d is duplicated", i, sourceFrame)
		}
		seen[sourceFrame] = struct{}{}
		if m.sourceEnd > 0 && sourceFrame >= m.sourceEnd {
			return nil, fmt.Errorf(
				"must_keep[%d]: source frame %d is outside source range [%d, %d)",
				i, sourceFrame, m.sourceStart, m.sourceEnd,
			)
		}
		sourceAtStart := m.Position(float64(m.timelineStart))
		sourceAtEnd := m.Position(float64(m.timelineEnd) + 1)
		if float64(sourceFrame) < sourceAtStart-frameEpsilon ||
			float64(sourceFrame) >= sourceAtEnd-frameEpsilon {
			return nil, fmt.Errorf(
				"must_keep[%d]: source frame %d is outside the shot's mapped source range [%.6f, %.6f)",
				i, sourceFrame, sourceAtStart, sourceAtEnd,
			)
		}

		position := m.Inverse(float64(sourceFrame))
		if position < float64(m.timelineStart)-frameEpsilon ||
			position > float64(m.timelineEnd)+1+frameEpsilon {
			return nil, fmt.Errorf(
				"must_keep[%d]: source frame %d maps to timeline %.6f, outside shot range [%d, %d]",
				i, sourceFrame, position, m.timelineStart, m.timelineEnd,
			)
		}
		nearest := int64(math.Round(position))
		if nearest < m.timelineStart {
			nearest = m.timelineStart
		}
		if nearest > m.timelineEnd {
			nearest = m.timelineEnd
		}
		nearestPosition := m.Position(float64(nearest))
		nearestSource := floorFrame(nearestPosition)
		deltaSource := nearestPosition - float64(sourceFrame)
		selectedFrame, selected := m.selectedFrame(sourceFrame)
		exactBoundary := selected && math.Abs(position-float64(selectedFrame)) <= frameEpsilon
		status := "not_sampled"
		reason := fmt.Sprintf(
			"no timeline sample selects source frame %d; nearest sample is timeline frame %d, which maps to source %.6f",
			sourceFrame, nearest, nearestPosition,
		)
		if selected {
			status = "sampled_mid_frame"
			reason = fmt.Sprintf(
				"source frame %d is selected by timeline frame %d, but does not start on that sample",
				sourceFrame, selectedFrame,
			)
		}
		if exactBoundary {
			status = "exact"
			reason = fmt.Sprintf("source frame starts exactly on timeline frame %d", selectedFrame)
		}
		if !selected {
			reason = fmt.Sprintf(
				"source frame falls %.6f timeline frames from timeline frame %d; no timeline sample selects it and the nearest sample maps to source %.6f (%.6f source frames away)",
				position-float64(nearest), nearest, nearestPosition, deltaSource,
			)
		}
		keys = append(keys, KeyReport{
			SourceFrame:             sourceFrame,
			SourceTimecode:          Timecode(sourceFrame, m.sourceFPS),
			Label:                   marker.Label,
			TimelinePosition:        position,
			NearestTimelineFrame:    nearest,
			NearestTimelineTimecode: Timecode(nearest, m.timelineFPS),
			NearestSourceFrame:      nearestSource,
			DeltaTimelineFrames:     position - float64(nearest),
			NearestSourcePosition:   nearestPosition,
			DeltaSourceFrames:       deltaSource,
			PlaybackSpeed:           m.curve.SpeedAt(position),
			Equivalent:              selected,
			Selected:                selected,
			ExactBoundary:           exactBoundary,
			SelectionStatus:         status,
			Reason:                  reason,
		})
	}
	sort.Slice(keys, func(i, j int) bool {
		return keys[i].SourceFrame < keys[j].SourceFrame
	})
	return keys, nil
}

func (m mapper) resolveMarker(marker MustKeep) (int64, error) {
	set := 0
	if marker.SourceFrame != nil {
		set++
	}
	if marker.SourceFrameOffset != nil {
		set++
	}
	if marker.SourceSeconds != nil {
		set++
	}
	if set != 1 {
		return 0, fmt.Errorf("set exactly one of source_frame, source_frame_offset, or source_seconds")
	}

	var frame float64
	switch {
	case marker.SourceFrame != nil:
		frame = float64(*marker.SourceFrame)
	case marker.SourceFrameOffset != nil:
		frame = float64(m.sourceStart + *marker.SourceFrameOffset)
	case marker.SourceSeconds != nil:
		frame = float64(m.sourceStart) + *marker.SourceSeconds*m.sourceFPS
	}
	rounded := math.Round(frame)
	if math.Abs(frame-rounded) > frameEpsilon {
		return 0, fmt.Errorf("marker resolves to non-integer source frame %.6f", frame)
	}
	sourceFrame := int64(rounded)
	if sourceFrame < m.sourceStart {
		return 0, fmt.Errorf("source frame %d is before source start frame %d", sourceFrame, m.sourceStart)
	}
	return sourceFrame, nil
}

func (m mapper) pullFrames(keys []KeyReport) []PullFrame {
	first := floorFrame(m.Position(float64(m.timelineStart)) + frameEpsilon)
	last := ceilFrame(m.Position(float64(m.timelineEnd)+1) - frameEpsilon)
	if first < m.sourceStart {
		first = m.sourceStart
	}
	if m.sourceEnd > 0 && last > m.sourceEnd {
		last = m.sourceEnd
	}
	if last < first {
		return nil
	}

	keyLabels := make(map[int64]string, len(keys))
	for _, key := range keys {
		keyLabels[key.SourceFrame] = key.Label
	}

	frames := make([]PullFrame, 0, int(last-first))
	for sourceFrame := first; sourceFrame < last; sourceFrame++ {
		position := m.Inverse(float64(sourceFrame))
		selectedFrame, selected := m.selectedFrame(sourceFrame)
		nearest := int64(math.Round(position))
		if nearest < m.timelineStart {
			nearest = m.timelineStart
		}
		if nearest > m.timelineEnd {
			nearest = m.timelineEnd
		}
		delta := position - float64(nearest)
		exactBoundary := selected && math.Abs(position-float64(selectedFrame)) <= frameEpsilon
		mapping := "non_equivalent"
		if selected {
			mapping = "sampled"
		}
		if exactBoundary {
			mapping = "exact"
		}
		label, mustKeep := keyLabels[sourceFrame]
		frames = append(frames, PullFrame{
			SourceFrame:          sourceFrame,
			SourceTimecode:       Timecode(sourceFrame, m.sourceFPS),
			TimelinePosition:     position,
			NearestTimelineFrame: nearest,
			TimelineDeltaFrames:  delta,
			PlaybackSpeed:        m.curve.SpeedAt(position),
			MustKeep:             mustKeep,
			Label:                label,
			Equivalent:           selected,
			ExactBoundary:        exactBoundary,
			Mapping:              mapping,
		})
	}
	return frames
}

func (m mapper) selectedFrame(sourceFrame int64) (int64, bool) {
	startPosition := m.Inverse(float64(sourceFrame))
	endPosition := m.Inverse(float64(sourceFrame + 1))
	first := ceilFrame(startPosition)
	last := ceilFrame(endPosition) - 1
	if first < m.timelineStart {
		first = m.timelineStart
	}
	if last > m.timelineEnd {
		last = m.timelineEnd
	}
	if first > last {
		return 0, false
	}
	return first, true
}

func buildWarnings(report ShotReport) []Warning {
	var warnings []Warning
	if report.Summary.NonEquivalentMappings > 0 {
		warnings = append(warnings, Warning{
			Code:   "SOURCE_WINDOW_COLLAPSE",
			ShotID: report.ShotID,
			Message: fmt.Sprintf(
				"%d of %d timeline frames cover more than one source frame; sampling only at timeline rate is not equivalent",
				report.Summary.NonEquivalentMappings, report.Summary.TimelineFrames,
			),
		})
	}
	if report.Summary.MustKeepNonEquivalent > 0 {
		warnings = append(warnings, Warning{
			Code:   "KEY_ACTION_NOT_ON_TIMELINE",
			ShotID: report.ShotID,
			Message: fmt.Sprintf(
				"%d of %d must-keep source frames are not selected by any timeline sample; pull them explicitly",
				report.Summary.MustKeepNonEquivalent, report.Summary.MustKeepFrames,
			),
		})
	}
	if report.Summary.MustKeepSampledMid > 0 {
		warnings = append(warnings, Warning{
			Code:   "KEY_ACTION_MID_FRAME",
			ShotID: report.ShotID,
			Message: fmt.Sprintf(
				"%d must-keep source frames are selected inside their source interval rather than on a timeline boundary; retain the exact source frames",
				report.Summary.MustKeepSampledMid,
			),
		})
	}
	if report.SourceFPS < report.TimelineFPS {
		warnings = append(warnings, Warning{
			Code:    "SOURCE_RATE_BELOW_TIMELINE",
			ShotID:  report.ShotID,
			Message: "source frame rate is below timeline frame rate; held source frames will be reused",
		})
	}
	return warnings
}

func floorFrame(value float64) int64 {
	return int64(math.Floor(value + frameEpsilon))
}

func ceilFrame(value float64) int64 {
	return int64(math.Ceil(value - frameEpsilon))
}

func sourcePhase(position float64) float64 {
	phase := position - float64(floorFrame(position))
	if phase < 0 {
		return phase + 1
	}
	return phase
}
