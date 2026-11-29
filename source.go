package bounceaudit

import "math"

// ProgramMaterial returns deterministic, non-trivial test material. The
// leading silence makes look-ahead latency visible without relying on a
// particular host implementation.
func ProgramMaterial(samples int) []float64 {
	if samples <= 0 {
		return nil
	}
	out := make([]float64, samples)
	preRoll := min(12, samples/8)
	body := samples - preRoll
	if body == 0 {
		return out
	}

	for i := preRoll; i < samples; i++ {
		position := float64(i-preRoll) / float64(body)
		envelope := math.Pow(math.Sin(math.Pi*position), 0.7)
		carrier := 0.31*math.Sin(2*math.Pi*7.0*position) +
			0.17*math.Sin(2*math.Pi*17.0*position+0.4)
		if (i-preRoll)%43 == 0 {
			carrier += 0.36
		}
		out[i] = carrier * envelope
	}
	return out
}
