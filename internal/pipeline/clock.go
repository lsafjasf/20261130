package pipeline

// Clock is a free-running oscillator observed against the reference
// (genlock) timeline. t_local = t_ref * (1 + driftPPM/1e6) + offset.
type Clock struct {
	Offset   float64 // seconds, local clock offset vs reference
	DriftPPM float64 // frequency error in parts per million
}

// ToLocal converts a reference-timeline timestamp to this clock's domain.
func (c Clock) ToLocal(tRef float64) float64 {
	return tRef*(1+c.DriftPPM/1e6) + c.Offset
}

// ToRef converts a local timestamp back to the reference timeline using
// the clock's true parameters.
func (c Clock) ToRef(tLocal float64) float64 {
	return (tLocal - c.Offset) / (1 + c.DriftPPM/1e6)
}

// Alignment holds estimated clock parameters used to align timestamps
// from one clock domain onto the reference timeline.
type Alignment struct {
	Offset   float64
	DriftPPM float64
}

// ToRef maps a local timestamp to the reference timeline using estimates.
func (a Alignment) ToRef(tLocal float64) float64 {
	return (tLocal - a.Offset) / (1 + a.DriftPPM/1e6)
}

// EstimateAlignment fits offset and drift from (tLocal, tRef) sample pairs
// using least squares on tRef = a*tLocal + b.
func EstimateAlignment(pairs [][2]float64) Alignment {
	n := float64(len(pairs))
	if n == 0 {
		return Alignment{}
	}
	var sumX, sumY, sumXY, sumXX float64
	for _, p := range pairs {
		sumX += p[0]
		sumY += p[1]
		sumXY += p[0] * p[1]
		sumXX += p[0] * p[0]
	}
	denom := n*sumXX - sumX*sumX
	if denom == 0 {
		return Alignment{Offset: sumY/n - sumX/n}
	}
	slope := (n*sumXY - sumX*sumY) / denom
	intercept := (sumY - slope*sumX) / n
	// tRef = slope*tLocal + intercept, match Alignment.ToRef form.
	return Alignment{
		Offset:   -intercept / slope,
		DriftPPM: (1/slope - 1) * 1e6,
	}
}
