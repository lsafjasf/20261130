package fan

import (
	"math"
	"sort"
)

type fanTrace struct {
	active []bool
	f0     []float64
	conf   []float64
}

func detectFan(frames []frameFeature, speech []bool, opts Options, sampleRate int) fanTrace {
	n := len(frames)
	trace := fanTrace{
		active: make([]bool, n),
		f0:     make([]float64, n),
		conf:   make([]float64, n),
	}
	if n == 0 {
		return trace
	}

	quality := make([]bool, n)
	for i, frame := range frames {
		quality[i] = frame.f0Hz >= opts.MinFanHz && frame.f0Hz <= opts.MaxFanHz &&
			frame.harmonicN >= 3 && frame.harmonicConf >= 0.35 && frame.flatness <= 0.25
	}
	radius := max(4, int(math.Round(0.14*float64(sampleRate)/float64(opts.HopSize))))

	for i, frame := range frames {
		if !quality[i] {
			continue
		}
		support, nonSpeechSupport := 0, 0
		for j := max(0, i-radius); j <= min(n-1, i+radius); j++ {
			if !quality[j] || frequencyRatio(frame.f0Hz, frames[j].f0Hz) > 0.04 {
				continue
			}
			support++
			if !speech[j] {
				nonSpeechSupport++
			}
		}
		score := frame.harmonicConf * (0.35 + 0.65*math.Min(1, float64(support)/6))
		accepted := support >= 4
		if speech[i] {
			accepted = support >= 6 && nonSpeechSupport >= 2
		}
		if accepted {
			trace.active[i] = true
			trace.f0[i] = frame.f0Hz
			trace.conf[i] = math.Min(1, score)
		}
	}

	fillFanGaps(&trace, max(2, int(0.30*float64(sampleRate)/float64(opts.HopSize))))
	pruneShortRuns(&trace, max(2, int(0.12*float64(sampleRate)/float64(opts.HopSize))))
	smoothFanTrack(&trace, max(1, int(0.08*float64(sampleRate)/float64(opts.HopSize))))
	trace.conf = smoothSeries(trace.conf, 2)

	return trace
}

func fillFanGaps(trace *fanTrace, maxGap int) {
	for i := 0; i < len(trace.active); i++ {
		if !trace.active[i] {
			continue
		}
		next := i + 1
		for next < len(trace.active) && !trace.active[next] {
			next++
		}
		if next >= len(trace.active) || next-i-1 > maxGap {
			continue
		}
		if frequencyRatio(trace.f0[i], trace.f0[next]) > 0.035 {
			continue
		}
		for j := i + 1; j < next; j++ {
			alpha := float64(j-i) / float64(next-i)
			trace.active[j] = true
			trace.f0[j] = trace.f0[i]*(1-alpha) + trace.f0[next]*alpha
			trace.conf[j] = math.Min(trace.conf[i], trace.conf[next]) * 0.9
		}
		i = next - 1
	}
}

func pruneShortRuns(trace *fanTrace, minFrames int) {
	for i := 0; i < len(trace.active); {
		if !trace.active[i] {
			i++
			continue
		}
		j := i
		for j < len(trace.active) && trace.active[j] {
			j++
		}
		if j-i < minFrames {
			for k := i; k < j; k++ {
				trace.active[k] = false
			}
		}
		i = j
	}
}

func smoothFanTrack(trace *fanTrace, radius int) {
	raw := append([]float64(nil), trace.f0...)
	for i := range trace.f0 {
		if !trace.active[i] {
			continue
		}
		var values []float64
		for j := max(0, i-radius); j <= min(len(raw)-1, i+radius); j++ {
			if trace.active[j] && frequencyRatio(raw[i], raw[j]) < 0.03 {
				values = append(values, raw[j])
			}
		}
		if len(values) > 0 {
			sort.Float64s(values)
			trace.f0[i] = values[len(values)/2]
		}
	}
}

func frequencyRatio(a, b float64) float64 {
	if a <= 0 || b <= 0 {
		if a <= 0 && b <= 0 {
			return 0
		}
		return math.Inf(1)
	}
	return math.Abs(a-b) / math.Min(a, b)
}

func buildFanEvents(trace fanTrace, frames []frameFeature, floor []float64, opts Options, sampleRate int) []FanEvent {
	var events []FanEvent
	maxSegmentFrames := max(1, int(opts.MaxSegment.Seconds()*float64(sampleRate)/float64(opts.HopSize)))
	for i := 0; i < len(trace.active); {
		if !trace.active[i] {
			i++
			continue
		}
		j := i + 1
		for j < len(trace.active) && trace.active[j] && j-i < maxSegmentFrames {
			median := trace.f0[(i+j)/2]
			if frequencyRatio(trace.f0[j], median) > 0.035 {
				break
			}
			j++
		}
		events = append(events, makeFanEvent(i, j, trace, frames, floor, sampleRate))
		i = j
	}
	return mergeFanEvents(events, 0.035)
}

func makeFanEvent(start, end int, trace fanTrace, frames []frameFeature, floor []float64, sampleRate int) FanEvent {
	f0s := make([]float64, 0, end-start)
	confs := make([]float64, 0, end-start)
	floors := make([]float64, 0, end-start)
	for i := start; i < end; i++ {
		if trace.active[i] {
			f0s = append(f0s, trace.f0[i])
			confs = append(confs, trace.conf[i])
			floors = append(floors, floor[i])
		}
	}
	sort.Float64s(f0s)
	f0 := medianFloat(f0s)
	startSample := frames[start].startSample
	endSample := lenFramesSamples(frames)
	if end < len(frames) {
		endSample = frames[end].startSample
	}
	return FanEvent{
		Span: Span{
			StartS:      float64(startSample) / float64(sampleRate),
			EndS:        float64(endSample) / float64(sampleRate),
			StartSample: startSample,
			EndSample:   endSample,
		},
		FundamentalHz: round1(f0),
		HarmonicsHz:   harmonicList(f0, 12, math.Min(6000, 0.45*float64(sampleRate))),
		Confidence:    round3(medianFloat(confs)),
		NoiseFloorDB:  round1(medianFloat(floors)),
	}
}
func mergeFanEvents(events []FanEvent, tolerance float64) []FanEvent {
	if len(events) == 0 {
		return nil
	}
	out := []FanEvent{events[0]}
	for _, event := range events[1:] {
		last := &out[len(out)-1]
		if event.StartSample == last.EndSample && frequencyRatio(event.FundamentalHz, last.FundamentalHz) <= tolerance {
			last.EndSample = event.EndSample
			last.EndS = event.EndS
			last.Confidence = (last.Confidence + event.Confidence) / 2
			continue
		}
		out = append(out, event)
	}
	return out
}

func harmonicList(f0 float64, maxCount int, maxHz float64) []float64 {
	if f0 <= 0 {
		return nil
	}
	count := min(maxCount, int(maxHz/f0))
	out := make([]float64, 0, count)
	for k := 1; k <= count; k++ {
		out = append(out, round1(f0*float64(k)))
	}
	return out
}

func medianFloat(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	return values[len(values)/2]
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
