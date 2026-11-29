package fan

import (
	"math"
	"sort"
	"time"
)

func buildRecommendations(report Report, frames []frameFeature, speech []bool, floor []float64, trace fanTrace, opts Options, sampleRate int) []Recommendation {
	total := lenFramesSamples(frames)
	if total == 0 {
		return nil
	}
	cuts := []int{0, total}
	for _, sentence := range report.Sentences {
		cuts = append(cuts,
			sampleAt(sentence.PaddedStartS, sampleRate, total),
			sampleAt(sentence.PaddedEndS, sampleRate, total),
		)
	}
	for _, event := range report.FanEvents {
		cuts = append(cuts, event.StartSample, event.EndSample)
	}
	cuts = uniqueInts(cuts)

	globalFloorMin := report.AGC.NoiseFloorMinDB
	var out []Recommendation
	for i := 0; i+1 < len(cuts); i++ {
		start, end := cuts[i], cuts[i+1]
		if end-start < int(0.03*float64(sampleRate)) {
			continue
		}
		rec := recommendInterval(report, frames, speech, floor, trace, opts, sampleRate, start, end, globalFloorMin)
		out = append(out, rec...)
	}
	out = mergeQuietRecommendations(out)
	if len(out) > 0 {
		out[0].StartSample = 0
		out[0].StartS = 0
		out[len(out)-1].EndSample = total
		out[len(out)-1].EndS = float64(total) / float64(sampleRate)
	}
	return out
}

func recommendInterval(report Report, frames []frameFeature, speech []bool, floor []float64, trace fanTrace, opts Options, sampleRate, start, end int, globalFloorMin float64) []Recommendation {
	speechRatio := speechOverlapRatio(report.Sentences, start, end, sampleRate)
	activeFanFrames, totalFrames, floorDB, rmsDB := intervalStats(frames, floor, trace, start, end)
	fanCoverage := 0.0
	if totalFrames > 0 {
		fanCoverage = float64(activeFanFrames) / float64(totalFrames)
	}
	event, eventConfidence := fanContext(report.FanEvents, start, end, sampleRate)
	isSpeech := speechRatio >= 0.15
	duration := float64(end-start) / float64(sampleRate)

	base := Recommendation{
		Span:               Span{StartSample: start, EndSample: end, StartS: float64(start) / float64(sampleRate), EndS: float64(end) / float64(sampleRate)},
		NoiseFloorDB:       round1(floorDB),
		AGCCompensationDB:  round1(math.Max(0, floorDB-globalFloorMin)),
		SpeechOverlapRatio: round3(speechRatio),
	}
	if isSpeech {
		base.PreserveEdges = true
		base.EdgeGuardMS = int(opts.SpeechGuard / time.Millisecond)
	}

	hasFan := event != nil && (eventConfidence >= 0.40 || fanCoverage >= 0.20)
	if isSpeech {
		if hasFan {
			base.Action = "adaptive_harmonic_notch"
			base.Reason = "对白段存在风扇谐波证据；只对列出的窄带谐波做动态衰减，句首句尾保留保护带，不做宽带门限。"
			base.Confidence = round3(math.Max(0.45, eventConfidence*0.75+fanCoverage*0.25))
			base.FundamentalHz = event.FundamentalHz
			base.HarmonicsHz = append([]float64(nil), event.HarmonicsHz...)
			base.NotchDepthDB = notchDepth(event, rmsDB, eventConfidence)
			base.NotchQ = round1(math.Max(4, event.FundamentalHz/12))
		} else {
			base.Action = "preserve_dialogue_ambience"
			base.Reason = "未在句段附近发现稳定风扇梳状谱；保留对白和真实环境声，避免自动增益后的宽带门限造成底噪起伏。"
			base.Confidence = round3(1 - math.Min(0.6, fanCoverage))
		}
		return splitLongSpeechRecommendation(base, opts, sampleRate, duration)
	}

	if hasFan && fanCoverage >= 0.15 {
		base.Action = "notch_fan_harmonics"
		base.Reason = "非语音段检测到持续谐波列与稳定转速；按分段基频设置陷波，保留非谐波环境声。"
		base.Confidence = round3(math.Max(0.50, eventConfidence*0.70+fanCoverage*0.30))
		base.FundamentalHz = event.FundamentalHz
		base.HarmonicsHz = append([]float64(nil), event.HarmonicsHz...)
		base.NotchDepthDB = notchDepth(event, rmsDB, eventConfidence)
		base.NotchQ = round1(math.Max(4, event.FundamentalHz/12))
	} else {
		base.Action = "preserve_ambience"
		base.Reason = "该段未形成稳定风扇谐波；按真实环境声保留，避免误删空调、脚步或房间混响。"
		base.Confidence = round3(math.Max(0.60, 1-fanCoverage))
	}
	return splitLongNoiseRecommendation(base, opts, sampleRate, duration)
}

func intervalStats(frames []frameFeature, floor []float64, trace fanTrace, start, end int) (active, total int, floorMedian, rmsMedian float64) {
	var floors, levels []float64
	for i, frame := range frames {
		if frame.startSample < start || frame.startSample >= end {
			continue
		}
		total++
		if trace.active[i] {
			active++
		}
		floors = append(floors, floor[i])
		levels = append(levels, frame.rmsDB)
	}
	if total == 0 {
		return 0, 0, -120, -120
	}
	sort.Float64s(floors)
	sort.Float64s(levels)
	return active, total, medianFloat(floors), medianFloat(levels)
}

func speechOverlapRatio(sentences []SpeechSpan, start, end, sampleRate int) float64 {
	if end <= start {
		return 0
	}
	var overlap int
	for _, sentence := range sentences {
		lo := max(start, sentence.StartSample)
		hi := min(end, sentence.EndSample)
		if hi > lo {
			overlap += hi - lo
		}
	}
	return math.Min(1, float64(overlap)/float64(end-start))
}

func fanContext(events []FanEvent, start, end, sampleRate int) (*FanEvent, float64) {
	var best *FanEvent
	bestScore := 0.0
	for i := range events {
		event := &events[i]
		overlap := max(0, min(end, event.EndSample)-max(start, event.StartSample))
		if overlap > 0 {
			score := float64(overlap)/float64(end-start)*0.7 + event.Confidence*0.3
			if score > bestScore {
				best, bestScore = event, score
			}
		}
	}
	if best != nil {
		return best, bestScore
	}
	// A fan that runs on both sides of a sentence is still useful for a dynamic
	// notch inside the sentence, but only when the frequency agrees.
	var before, after *FanEvent
	for i := range events {
		event := &events[i]
		if event.EndSample <= start && (before == nil || event.EndSample > before.EndSample) {
			before = event
		}
		if event.StartSample >= end && (after == nil || event.StartSample < after.StartSample) {
			after = event
		}
	}
	if before != nil && after != nil && frequencyRatio(before.FundamentalHz, after.FundamentalHz) <= 0.04 {
		maxGap := int(0.75 * float64(sampleRate))
		if start-before.EndSample > maxGap || after.StartSample-end > maxGap {
			return nil, 0
		}
		conf := math.Min(before.Confidence, after.Confidence) * 0.75
		return before, conf
	}
	return nil, 0
}

func notchDepth(event *FanEvent, rmsDB, confidence float64) float64 {
	if event == nil {
		return 0
	}
	snr := math.Max(0, rmsDB-event.NoiseFloorDB)
	depth := 6 + 0.55*snr + 6*confidence
	return round1(math.Max(6, math.Min(24, depth)))
}

func splitLongNoiseRecommendation(rec Recommendation, opts Options, sampleRate int, duration float64) []Recommendation {
	if duration <= opts.MaxSegment.Seconds() || rec.Action == "preserve_ambience" {
		return []Recommendation{rec}
	}
	parts := int(math.Ceil(duration / opts.MaxSegment.Seconds()))
	out := make([]Recommendation, 0, parts)
	totalSamples := rec.EndSample - rec.StartSample
	for i := 0; i < parts; i++ {
		start := rec.StartSample + totalSamples*i/parts
		end := rec.StartSample + totalSamples*(i+1)/parts
		part := rec
		part.StartSample, part.EndSample = start, end
		part.StartS = float64(start) / float64(sampleRate)
		part.EndS = float64(end) / float64(sampleRate)
		out = append(out, part)
	}
	return out
}

func splitLongSpeechRecommendation(rec Recommendation, opts Options, sampleRate int, duration float64) []Recommendation {
	// Sentence boundaries are more important than a uniform segment length.
	// Only exceptionally long monologues are split, with both edges kept.
	if duration <= 2*opts.MaxSegment.Seconds() {
		return []Recommendation{rec}
	}
	return splitLongNoiseRecommendation(rec, Options{MaxSegment: opts.MaxSegment}, sampleRate, duration)
}

func mergeQuietRecommendations(recs []Recommendation) []Recommendation {
	if len(recs) == 0 {
		return nil
	}
	out := []Recommendation{recs[0]}
	for _, rec := range recs[1:] {
		last := &out[len(out)-1]
		mergeable := last.Action == rec.Action &&
			last.PreserveEdges == rec.PreserveEdges &&
			last.SpeechOverlapRatio == 0 && rec.SpeechOverlapRatio == 0 &&
			last.EndSample == rec.StartSample &&
			frequencyRatio(last.FundamentalHz, rec.FundamentalHz) < 0.02 &&
			math.Abs(last.NotchDepthDB-rec.NotchDepthDB) < 1.5
		if !mergeable {
			out = append(out, rec)
			continue
		}
		last.EndSample = rec.EndSample
		last.EndS = rec.EndS
		last.Confidence = round3((last.Confidence + rec.Confidence) / 2)
	}
	return out
}

func uniqueInts(values []int) []int {
	sort.Ints(values)
	out := values[:0]
	for _, value := range values {
		if len(out) == 0 || out[len(out)-1] != value {
			out = append(out, value)
		}
	}
	return out
}
