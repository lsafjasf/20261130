package clipmerge

import "fmt"

func buildReport(clips []preparedClip, trims map[int]trimDecision, boundaries []Boundary, tb Timebase) (*Report, error) {
	report := &Report{
		NewClips:   make([]OutputClip, 0, len(clips)),
		Boundaries: boundaries,
	}
	var previousEnd int64
	for i := range clips {
		p := &clips[i]
		trim := trims[i]
		if trim.frames < 0 || trim.frames >= p.valid {
			return nil, fmt.Errorf("clip %q: invalid head trim of %d frame(s)", p.ID, trim.frames)
		}
		headOffset := int64(0)
		if trim.bytes > 0 {
			headOffset = p.Head.Offset + p.Head.Bytes
		}
		if headOffset >= p.good {
			return nil, fmt.Errorf("clip %q: no bytes remain after trimming head", p.ID)
		}
		frames := p.valid - trim.frames
		timelineStart := p.startAbs + trim.frames
		timelineEnd := timelineStart + frames
		if i > 0 && timelineStart != previousEnd {
			report.Asset.Contiguous = false
		}
		if i == 0 {
			report.Asset.StartTimecode = FormatTimecode(timelineStart, tb, p.start.Drop)
			report.Asset.TimelineStartFrame = timelineStart
		}
		previousEnd = timelineEnd
		br := ByteRange{
			Source:       p.Path,
			Offset:       headOffset,
			EndExclusive: p.good,
			Bytes:        p.good - headOffset,
		}
		oc := OutputClip{
			Name:                 p.ID,
			SourceClip:           p.ID,
			StartTimecode:        FormatTimecode(timelineStart, tb, p.start.Drop),
			EndTimecodeExclusive: FormatTimecode(timelineEnd, tb, p.start.Drop),
			TimelineStartFrame:   timelineStart,
			TimelineEndFrame:     timelineEnd,
			Frames:               frames,
			TrimmedHeadBytes:     trim.bytes,
			TrimmedTailBytes:     p.Size - p.good,
			Ranges:               []ByteRange{br},
		}
		report.NewClips = append(report.NewClips, oc)
		report.Asset.Ranges = append(report.Asset.Ranges, br)
		report.Asset.Frames += frames
		report.Asset.Bytes += br.Bytes
	}
	if len(report.NewClips) == 0 {
		return nil, fmt.Errorf("reconstruction produced no clips")
	}
	report.Asset.TimelineEndFrame = previousEnd
	last := report.NewClips[len(report.NewClips)-1]
	report.Asset.EndTimecodeExclusive = last.EndTimecodeExclusive
	report.Asset.SpanFrames = previousEnd - report.Asset.TimelineStartFrame
	report.Asset.Contiguous = report.Asset.SpanFrames == report.Asset.Frames
	return report, nil
}
