package fan

import (
	"math"
	"sort"

	"fanreducer/internal/dsp"
)

type frameFeature struct {
	startSample  int
	endSample    int
	centerS      float64
	rmsDB        float64
	centroidHz   float64
	flatness     float64
	flux         float64
	highRatio    float64
	f0Hz         float64
	harmonicConf float64
	harmonicN    int
}

func extractFrames(samples []float64, sampleRate, frameSize, hopSize int, minFanHz, maxFanHz float64) ([]frameFeature, error) {
	nfft := dsp.NextPowerOfTwo(frameSize * 2)
	fft, err := dsp.NewFFT(nfft)
	if err != nil {
		return nil, err
	}
	window := hannWindow(frameSize)
	re := make([]float64, nfft)
	im := make([]float64, nfft)
	power := make([]float64, nfft/2+1)
	prev := make([]float64, nfft/2+1)
	df := float64(sampleRate) / float64(nfft)
	frames := make([]frameFeature, 0, (len(samples)+hopSize-1)/hopSize)

	for start := 0; start < len(samples); start += hopSize {
		end := min(start+frameSize, len(samples))
		raw := samples[start:end]
		clear(re)
		clear(im)

		var sumSquares float64
		for i, sample := range raw {
			sumSquares += sample * sample
			re[i] = sample * window[i]
		}
		fft.Forward(re, im)

		var totalPower float64
		for bin := range power {
			p := re[bin]*re[bin] + im[bin]*im[bin]
			power[bin] = p
			if bin > 0 && float64(bin)*df < float64(sampleRate)/2 {
				totalPower += p
			}
		}

		feat := frameFeature{
			startSample: start,
			endSample:   min(start+hopSize, len(samples)),
			centerS:     (float64(start) + float64(frameSize)/2) / float64(sampleRate),
			rmsDB:       amplitudeDB(math.Sqrt(sumSquares / math.Max(1, float64(len(raw))))),
			centroidHz:  spectralCentroid(power, df),
			flatness:    spectralFlatness(power, df, float64(sampleRate)),
			highRatio:   bandPower(power, df, 2000, 8000),
		}
		feat.flux = spectralFlux(power, prev, totalPower)
		copy(prev, power)
		feat.f0Hz, feat.harmonicConf, feat.harmonicN = fanCandidate(
			power, df, float64(sampleRate), minFanHz, maxFanHz,
		)
		frames = append(frames, feat)
	}
	return frames, nil
}

func hannWindow(n int) []float64 {
	window := make([]float64, n)
	if n == 1 {
		window[0] = 1
		return window
	}
	for i := range window {
		window[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n-1))
	}
	return window
}

func amplitudeDB(amplitude float64) float64 {
	return 20 * math.Log10(math.Max(amplitude, 1e-12))
}

func spectralCentroid(power []float64, df float64) float64 {
	var weighted, total float64
	for bin := 1; bin < len(power); bin++ {
		weighted += float64(bin) * df * power[bin]
		total += power[bin]
	}
	if total == 0 {
		return 0
	}
	return weighted / total
}

func spectralFlatness(power []float64, df, sampleRate float64) float64 {
	lo := max(1, int(80/df))
	hi := min(len(power)-1, int(math.Min(8000, sampleRate*0.45)/df))
	if hi <= lo {
		return 0
	}
	var logSum, linearSum float64
	count := 0
	for bin := lo; bin <= hi; bin++ {
		p := power[bin] + 1e-20
		logSum += math.Log(p)
		linearSum += p
		count++
	}
	if count == 0 || linearSum == 0 {
		return 0
	}
	geo := math.Exp(logSum / float64(count))
	arith := linearSum / float64(count)
	return math.Min(1, geo/arith)
}

func bandPower(power []float64, df, loHz, hiHz float64) float64 {
	lo := max(1, int(math.Ceil(loHz/df)))
	hi := min(len(power)-1, int(math.Floor(hiHz/df)))
	var sum float64
	for bin := lo; bin <= hi; bin++ {
		sum += power[bin]
	}
	return sum
}

func spectralFlux(power, previous []float64, total float64) float64 {
	if total <= 0 {
		return 0
	}
	var flux, currentEnergy, previousEnergy float64
	for bin := 1; bin < len(power); bin++ {
		current := math.Sqrt(power[bin])
		prior := math.Sqrt(previous[bin])
		diff := current - prior
		if diff > 0 {
			flux += diff
		}
		currentEnergy += current
		previousEnergy += prior
	}
	scale := math.Max(1e-12, (currentEnergy+previousEnergy)/2)
	return math.Min(1, flux/scale)
}

// fanCandidate finds a fundamental with a stable harmonic comb. A cepstral
// step is intentionally avoided here: short analysis frames and low blade-pass
// frequencies produce a very broad first rahmonic, while local peak validation
// provides a more reliable confidence value for the interview use case.
func fanCandidate(power []float64, df, sampleRate, minHz, maxHz float64) (float64, float64, int) {
	db := make([]float64, len(power))
	var maxDB float64
	for i, p := range power {
		db[i] = 10 * math.Log10(math.Max(p, 1e-20))
		if i > 0 {
			maxDB = math.Max(maxDB, db[i])
		}
	}

	lo := max(2, int(math.Ceil(minHz/df)))
	hi := min(len(db)-3, int(math.Floor(maxHz/df)))
	candidates := make([]float64, 0, 16)
	for bin := lo; bin <= hi; bin++ {
		if db[bin] < maxDB-48 || db[bin] < db[bin-2] || db[bin] < db[bin+2] {
			continue
		}
		freq := (float64(bin) + parabolicOffset(db, bin)) * df
		candidates = append(candidates, freq)
	}

	bestConf, bestF0, bestN := 0.0, 0.0, 0
	for _, candidate := range candidates {
		conf, count := scoreComb(db, df, candidate, sampleRate)
		// A lower fundamental explains more of the harmonic series. This small
		// prior prevents an even harmonic from winning when the true
		// fundamental is present but a few dB weaker.
		conf *= 1 + 0.08*math.Min(float64(count), 8)/8
		if conf > bestConf {
			bestConf, bestF0, bestN = conf, candidate, count
		}
	}
	return bestF0, math.Min(1, bestConf), bestN
}

func scoreComb(db []float64, df, f0, sampleRate float64) (float64, int) {
	if f0 <= 0 {
		return 0, 0
	}
	nyquist := sampleRate / 2
	harmonics := min(20, int(math.Min(6000, nyquist*0.9)/f0))
	if harmonics < 4 {
		return 0, 0
	}
	searchBins := max(1, int(math.Round(f0*0.012/df)))
	var weightedProminence, weightSum float64
	valid := 0
	for k := 1; k <= harmonics; k++ {
		center := int(math.Round(float64(k) * f0 / df))
		if center+searchBins >= len(db) {
			break
		}
		_, peakDB := localPeak(db, center, searchBins)
		baseline := localBaseline(db, center, max(4, searchBins+3), max(4, int(math.Round(0.30*f0/df))))
		prominence := peakDB - baseline
		weight := 1 / math.Sqrt(float64(k))
		weightSum += weight
		if prominence > 3 {
			valid++
			weightedProminence += math.Min(30, prominence) * weight
		}
		if k == 1 && prominence <= 2.5 {
			return 0, 0
		}
	}
	if weightSum == 0 || valid < 3 {
		return 0, 0
	}
	coverage := float64(valid) / (float64(valid) + 2)
	strength := math.Min(1, weightedProminence/(weightSum*10))
	conf := 0.58*coverage + 0.42*strength
	if valid < 4 {
		conf *= 0.7
	}
	return math.Min(1, conf), valid
}

func parabolicOffset(values []float64, index int) float64 {
	if index <= 0 || index >= len(values)-1 {
		return 0
	}
	left, center, right := values[index-1], values[index], values[index+1]
	denominator := left - 2*center + right
	if math.Abs(denominator) < 1e-12 {
		return 0
	}
	offset := 0.5 * (left - right) / denominator
	if offset < -0.5 || offset > 0.5 {
		return 0
	}
	return offset
}

func localPeak(values []float64, center, radius int) (int, float64) {
	lo := max(0, center-radius)
	hi := min(len(values)-1, center+radius)
	best := center
	for i := lo; i <= hi; i++ {
		if values[i] > values[best] {
			best = i
		}
	}
	return best, values[best]
}

func localBaseline(values []float64, center, exclude, radius int) float64 {
	lo := max(1, center-exclude-radius)
	hi := min(len(values)-1, center+exclude+radius)
	samples := make([]float64, 0, 2*radius)
	for i := lo; i <= hi; i++ {
		if i >= center-exclude && i <= center+exclude {
			continue
		}
		samples = append(samples, values[i])
	}
	if len(samples) == 0 {
		return values[center]
	}
	sort.Float64s(samples)
	return samples[len(samples)/2]
}
