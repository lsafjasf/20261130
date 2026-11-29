package fan

import (
	"errors"
	"math"
	"sort"
)

// Analyze inspects mono samples in [-1, 1]. It returns edit advice only; the
// input audio is never modified.
func Analyze(samples []float64, sampleRate int, opts Options) (Report, error) {
	if sampleRate <= 0 {
		return Report{}, errors.New("sample rate must be positive")
	}
	if len(samples) == 0 {
		return Report{}, errors.New("audio is empty")
	}
	opts = opts.withDefaults(sampleRate)
	if opts.HopSize < 1 || opts.HopSize > opts.FrameSize {
		return Report{}, errors.New("hop size must be between 1 and frame size")
	}
	if opts.MinFanHz >= opts.MaxFanHz {
		return Report{}, errors.New("minimum fan frequency must be below maximum")
	}

	clean := make([]float64, len(samples))
	for i, sample := range samples {
		if math.IsNaN(sample) || math.IsInf(sample, 0) {
			sample = 0
		}
		clean[i] = math.Max(-1, math.Min(1, sample))
	}

	frames, err := extractFrames(clean, sampleRate, opts.FrameSize, opts.HopSize, opts.MinFanHz, opts.MaxFanHz)
	if err != nil {
		return Report{}, err
	}
	floor := estimateNoiseFloor(frames, sampleRate, opts.HopSize, nil)
	speech := detectSpeech(frames, floor, sampleRate, opts.HopSize, opts.VADMarginDB)
	floor = estimateNoiseFloor(frames, sampleRate, opts.HopSize, speech)
	speech = detectSpeech(frames, floor, sampleRate, opts.HopSize, opts.VADMarginDB)
	sentences := speechSpans(speech, frames, sampleRate, opts.HopSize, opts.SpeechGuard)

	trace := detectFan(frames, speech, opts, sampleRate)
	events := buildFanEvents(trace, frames, floor, opts, sampleRate)
	fanSummary := summarizeFan(trace, frames, opts, sampleRate)
	agc := summarizeAGC(floor, speech)

	report := Report{
		SampleRate: sampleRate,
		DurationS:  round3(float64(len(clean)) / float64(sampleRate)),
		FrameMS:    round1(1000 * float64(opts.FrameSize) / float64(sampleRate)),
		HopMS:      round1(1000 * float64(opts.HopSize) / float64(sampleRate)),
		Fan:        fanSummary,
		AGC:        agc,
		Sentences:  sentences,
		FanEvents:  events,
	}
	report.Suggestions = buildRecommendations(report, frames, speech, floor, trace, opts, sampleRate)
	report.Warnings = buildWarnings(report, frames, speech)
	if report.Sentences == nil {
		report.Sentences = []SpeechSpan{}
	}
	if report.FanEvents == nil {
		report.FanEvents = []FanEvent{}
	}
	if report.Suggestions == nil {
		report.Suggestions = []Recommendation{}
	}
	return report, nil
}

func summarizeAGC(floor []float64, speech []bool) AGCInfo {
	values := make([]float64, 0, len(floor))
	for i, value := range floor {
		if !speech[i] {
			values = append(values, value)
		}
	}
	if len(values) < 10 {
		values = values[:0]
		values = append(values, floor...)
	}
	sort.Float64s(values)
	info := AGCInfo{}
	if len(values) == 0 {
		return info
	}
	info.NoiseFloorMinDB = round1(percentileSorted(values, 0.10))
	info.NoiseFloorMaxDB = round1(percentileSorted(values, 0.90))
	info.NoiseFloorRangeDB = round1(info.NoiseFloorMaxDB - info.NoiseFloorMinDB)
	info.LikeRamp = info.NoiseFloorRangeDB >= 4
	return info
}

func summarizeFan(trace fanTrace, frames []frameFeature, opts Options, sampleRate int) FanSummary {
	var f0s []float64
	for i, active := range trace.active {
		if active {
			f0s = append(f0s, trace.f0[i])
		}
	}
	if len(f0s) == 0 {
		return FanSummary{Detected: false, StableSpeed: true}
	}
	sort.Float64s(f0s)
	median := medianFloat(f0s)
	p10 := percentileSorted(f0s, 0.10)
	p90 := percentileSorted(f0s, 0.90)
	summary := FanSummary{
		Detected:          true,
		FundamentalHz:     round1(median),
		BladePassPeriodMS: round1(1000 / median),
		Blades:            opts.FanBlades,
		StableSpeed:       math.Abs(p90-p10)/median < 0.02,
	}
	summary.RPMPeriodS, summary.RPMPeriodConf = rpmModulationPeriod(trace, sampleRate, opts.HopSize)
	if opts.FanBlades > 0 {
		summary.EstimatedRPM = []float64{
			round1(p10 * 60 / float64(opts.FanBlades)),
			round1(p90 * 60 / float64(opts.FanBlades)),
		}
	}
	return summary
}

func rpmModulationPeriod(trace fanTrace, sampleRate, hopSize int) (float64, float64) {
	active := append([]bool(nil), trace.active...)
	frequencies := append([]float64(nil), trace.f0...)
	maxBridge := max(2, int(2.5*float64(sampleRate)/float64(hopSize)))
	for i := 0; i < len(active); i++ {
		if !active[i] {
			continue
		}
		next := i + 1
		for next < len(active) && !active[next] {
			next++
		}
		if next >= len(active) || next-i-1 > maxBridge {
			continue
		}
		for j := i + 1; j < next; j++ {
			alpha := float64(j-i) / float64(next-i)
			active[j] = true
			frequencies[j] = frequencies[i]*(1-alpha) + frequencies[next]*alpha
		}
		i = next - 1
	}

	lo, hi := longestActiveRun(active)
	if hi-lo < 30 {
		return 0, 0
	}
	segment := frequencies[lo:hi]
	mean := 0.0
	for _, value := range segment {
		mean += value
	}
	mean /= float64(len(segment))
	var variance float64
	for _, value := range segment {
		variance += (value - mean) * (value - mean)
	}
	if math.Sqrt(variance/float64(len(segment)))/mean < 0.012 {
		return 0, 1
	}

	// Remove a linear RPM drift before looking for a repeating modulation. A
	// single ramp is not a speed cycle, and would otherwise dominate the
	// low-frequency end of the search.
	n := len(segment)
	var sumT, sumX, sumTT, sumTX float64
	for i, value := range segment {
		t := float64(i)
		sumT += t
		sumX += value
		sumTT += t * t
		sumTX += t * value
	}
	denominator := float64(n)*sumTT - sumT*sumT
	var slope, intercept float64
	if math.Abs(denominator) > 1e-12 {
		slope = (float64(n)*sumTX - sumT*sumX) / denominator
		intercept = (sumX - slope*sumT) / float64(n)
	} else {
		intercept = mean
	}
	residual := make([]float64, n)
	window := make([]float64, n)
	var weightedEnergy, windowSum, windowSquareSum float64
	for i := range residual {
		residual[i] = segment[i] - (intercept + slope*float64(i))
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(max(1, n-1)))
		x := residual[i] * window[i]
		weightedEnergy += x * x
		windowSum += window[i]
		windowSquareSum += window[i] * window[i]
	}
	if weightedEnergy <= 0 || windowSum <= 0 {
		return 0, 0
	}

	minHz := 0.1
	maxHz := math.Min(2.0, 0.45*float64(sampleRate)/float64(hopSize))
	step := 0.005
	bestHz, bestPower := 0.0, 0.0
	powers := make(map[int]float64)
	for hz := minHz; hz <= maxHz; hz += step {
		var re, im float64
		for i := range residual {
			angle := 2 * math.Pi * hz * float64(i) * float64(hopSize) / float64(sampleRate)
			x := residual[i] * window[i]
			re += x * math.Cos(angle)
			im -= x * math.Sin(angle)
		}
		power := re*re + im*im
		slot := int(math.Round(hz / step))
		powers[slot] = power
		if power > bestPower {
			bestHz, bestPower = hz, power
		}
	}
	scale := windowSum * windowSum * weightedEnergy / math.Max(1e-12, windowSquareSum)
	confidence := math.Min(1, 2*bestPower/scale)
	if confidence < 0.20 || bestHz <= 0 {
		return 0, round3(confidence)
	}
	slot := int(math.Round(bestHz / step))
	left, center, right := powers[slot-1], powers[slot], powers[slot+1]
	denom := left - 2*center + right
	if math.Abs(denom) > 1e-12 {
		offset := 0.5 * (left - right) / denom
		if offset >= -0.5 && offset <= 0.5 {
			bestHz += offset * step
		}
	}
	return round3(1 / bestHz), round3(confidence)
}

func longestActiveRun(active []bool) (int, int) {
	bestStart, bestEnd := 0, 0
	for i := 0; i < len(active); {
		if !active[i] {
			i++
			continue
		}
		j := i
		for j < len(active) && active[j] {
			j++
		}
		if j-i > bestEnd-bestStart {
			bestStart, bestEnd = i, j
		}
		i = j
	}
	return bestStart, bestEnd
}

func buildWarnings(report Report, frames []frameFeature, speech []bool) []string {
	var warnings []string
	if len(report.Sentences) == 0 {
		warnings = append(warnings, "未检测到明确语音段；建议先人工确认输入声道和电平。")
	}
	if !report.Fan.Detected {
		warnings = append(warnings, "未发现持续稳定的风扇谐波；宽带环境声默认保留。")
	}
	speechFrames := 0
	for _, value := range speech {
		if value {
			speechFrames++
		}
	}
	if len(frames) > 0 && float64(speechFrames)/float64(len(frames)) > 0.95 {
		warnings = append(warnings, "语音活动接近全程，风扇与持续元音的区分置信度会下降。")
	}
	if report.AGC.LikeRamp {
		warnings = append(warnings, "非语音底噪变化超过 4 dB，疑似 AGC 或转速变化；请使用分段动态参数。")
	}
	return warnings
}

func sampleAt(seconds float64, sampleRate, total int) int {
	return max(0, min(total, int(math.Round(seconds*float64(sampleRate)))))
}
