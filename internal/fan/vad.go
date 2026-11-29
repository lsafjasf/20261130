package fan

import (
	"math"
	"sort"
	"time"
)

func estimateNoiseFloor(frames []frameFeature, sampleRate, hopSize int, speech []bool) []float64 {
	radius := max(8, int((2*time.Second).Seconds()*float64(sampleRate)/float64(hopSize)))
	floor := make([]float64, len(frames))
	for i := range frames {
		lo := max(0, i-radius)
		hi := min(len(frames), i+radius+1)
		values := make([]float64, 0, hi-lo)
		for j := lo; j < hi; j++ {
			if speech != nil && speech[j] {
				continue
			}
			values = append(values, frames[j].rmsDB)
		}
		if len(values) < 5 {
			values = values[:0]
			for j := lo; j < hi; j++ {
				values = append(values, frames[j].rmsDB)
			}
		}
		sort.Float64s(values)
		floor[i] = percentileSorted(values, 0.15)
	}
	return smoothSeries(floor, max(1, int((40*time.Millisecond).Seconds()*float64(sampleRate)/float64(hopSize))))
}

func percentileSorted(sorted []float64, fraction float64) float64 {
	if len(sorted) == 0 {
		return -120
	}
	pos := fraction * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := min(len(sorted)-1, lo+1)
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func smoothSeries(values []float64, radius int) []float64 {
	if radius <= 0 || len(values) == 0 {
		return values
	}
	out := make([]float64, len(values))
	var sum float64
	for i := 0; i < len(values); i++ {
		sum += values[i]
		if i >= 2*radius+1 {
			sum -= values[i-2*radius-1]
		}
		lo := max(0, i-radius)
		hi := min(len(values)-1, i+radius)
		out[i] = sum / float64(hi-lo+1)
	}
	return out
}

func detectSpeech(frames []frameFeature, floor []float64, sampleRate, hopSize int, marginDB float64) []bool {
	speech := make([]bool, len(frames))
	hangoverFrames := max(1, int((60*time.Millisecond).Seconds()*float64(sampleRate)/float64(hopSize)))
	active := false
	remaining := 0
	for i, frame := range frames {
		above := frame.rmsDB - floor[i]
		hasChange := frame.flux >= 0.055 || (frame.flatness >= 0.20 && frame.highRatio > 0)
		onset := above >= marginDB && hasChange
		continueSpeech := active && above >= math.Max(3.0, marginDB*0.40)
		if onset || continueSpeech {
			active = true
			remaining = hangoverFrames
			speech[i] = true
			continue
		}
		if remaining > 0 {
			remaining--
			speech[i] = true
			continue
		}
		active = false
	}
	return speech
}

func speechSpans(speech []bool, frames []frameFeature, sampleRate, hopSize int, guard time.Duration) []SpeechSpan {
	raw := boolSpans(speech, frames, sampleRate)
	merged := make([]Span, 0, len(raw))
	mergeGap := int(0.28 * float64(sampleRate))
	minSpeech := int(0.12 * float64(sampleRate))
	for _, span := range raw {
		if len(merged) > 0 && span.StartSample-merged[len(merged)-1].EndSample <= mergeGap {
			if span.EndSample > merged[len(merged)-1].EndSample {
				merged[len(merged)-1].EndSample = span.EndSample
				merged[len(merged)-1].EndS = float64(span.EndSample) / float64(sampleRate)
			}
			continue
		}
		merged = append(merged, span)
	}
	kept := merged[:0]
	for _, span := range merged {
		if span.EndSample-span.StartSample >= minSpeech {
			kept = append(kept, span)
		}
	}
	merged = kept

	guardSamples := int(guard.Seconds() * float64(sampleRate))
	out := make([]SpeechSpan, 0, len(merged))
	for _, span := range merged {
		var confidenceSum float64
		var confidenceN int
		for i, frame := range frames {
			if frame.startSample >= span.StartSample && frame.startSample < span.EndSample && speech[i] {
				confidenceSum += math.Min(1, math.Max(0, frame.flux))
				confidenceN++
			}
		}
		confidence := 0.5
		if confidenceN > 0 {
			confidence = 0.55 + 0.45*math.Min(1, confidenceSum/float64(confidenceN))
		}
		paddedStart := max(0, span.StartSample-guardSamples)
		paddedEnd := min(lenFramesSamples(frames), span.EndSample+guardSamples)
		out = append(out, SpeechSpan{
			Span:         span,
			PaddedStartS: float64(paddedStart) / float64(sampleRate),
			PaddedEndS:   float64(paddedEnd) / float64(sampleRate),
			Confidence:   math.Round(confidence*1000) / 1000,
		})
	}
	return out
}

func boolSpans(values []bool, frames []frameFeature, sampleRate int) []Span {
	var spans []Span
	start := -1
	for i, value := range values {
		if value && start < 0 {
			start = i
		}
		if !value && start >= 0 {
			spans = append(spans, frameIndexSpan(frames, start, i, false, sampleRate))
			start = -1
		}
	}
	if start >= 0 {
		spans = append(spans, frameIndexSpan(frames, start, len(values), true, sampleRate))
	}
	return spans
}

func frameIndexSpan(frames []frameFeature, start, end int, atEOF bool, sampleRate int) Span {
	startSample := frames[start].startSample
	var endSample int
	if atEOF || end >= len(frames) {
		endSample = lenFramesSamples(frames)
	} else {
		endSample = frames[end].startSample
	}
	return Span{
		StartSample: startSample,
		EndSample:   endSample,
		StartS:      float64(startSample) / float64(sampleRate),
		EndS:        float64(endSample) / float64(sampleRate),
	}
}

func lenFramesSamples(frames []frameFeature) int {
	if len(frames) == 0 {
		return 0
	}
	return frames[len(frames)-1].endSample
}
