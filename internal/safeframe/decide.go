package safeframe

func buildTemporal(proxy sideAnalysis, cfg Config) TemporalEvidence {
	evidence := TemporalEvidence{Samples: len(proxy.samples), Decoded: proxy.decodeOK}
	if proxy.decodeOK < 2 {
		return evidence
	}
	stableFraction, candidateFraction := stabilityStats(
		proxy.frames, proxy.masks, cfg.StabilityTolerance)
	evidence.StableFraction = stableFraction
	evidence.CandidateFraction = candidateFraction
	evidence.StableFractionPass = stableFraction >= cfg.MinStableFraction

	var motionSum float64
	var motionPairs int
	for i := 1; i < len(proxy.frames); i++ {
		fraction, err := motionFraction(proxy.frames[i-1], proxy.frames[i],
			cfg.PixelChangeThreshold)
		if err != nil {
			continue
		}
		motionSum += fraction
		motionPairs++
	}
	if motionPairs > 0 {
		evidence.MotionFraction = motionSum / float64(motionPairs)
		evidence.MotionDiverse = evidence.MotionFraction >= cfg.MinMotionFraction
	}
	return evidence
}

func geometryPresent(sample SampleEvidence, component Component) bool {
	switch component {
	case ComponentSafetyFrame:
		return sample.Geometry.SafetyFrame
	case ComponentCenterMark:
		return sample.Geometry.CenterMark
	default:
		return false
	}
}

func presentCount(samples []SampleEvidence, component Component) (int, int) {
	present, valid := 0, 0
	for _, sample := range samples {
		if sample.Error != "" {
			continue
		}
		valid++
		if geometryPresent(sample, component) {
			present++
		}
	}
	return present, valid
}

func hasColorMatchPixels(samples []SampleEvidence) bool {
	for _, sample := range samples {
		if sample.ColorMatchCount > 0 {
			return true
		}
	}
	return false
}

func auditComponent(
	component Component,
	proxy sideAnalysis,
	original *sideAnalysis,
	temporal TemporalEvidence,
	clip Clip,
	cfg Config,
) ComponentEvidence {
	evidence := ComponentEvidence{
		Component:    component,
		ProxySamples: proxy.samples,
		Temporal:     temporal,
	}
	proxyPresent, proxyValid := presentCount(proxy.samples, component)
	if proxyValid > 0 {
		evidence.Temporal.PersistentFraction =
			float64(proxyPresent) / float64(proxyValid)
	}
	evidence.Temporal.PersistentPass =
		evidence.Temporal.PersistentFraction >= cfg.MinPersistentFraction
	evidence.PresentProxy = evidence.Temporal.PersistentPass

	if original != nil {
		evidence.OriginalSamples = original.samples
		originalPresent, _ := presentCount(original.samples, component)
		evidence.PresentOriginal = originalPresent > 0
		evidence.OverlapFraction = componentOverlap(component, proxy, *original)
	}

	if !evidence.PresentProxy {
		if proxyPresent == 0 {
			if hasColorMatchPixels(proxy.samples) {
				evidence.Reasons = append(evidence.Reasons, ReasonNoGeometryAtCandidate)
			} else {
				evidence.Reasons = append(evidence.Reasons, ReasonNoCandidatePixels)
			}
		} else {
			evidence.Reasons = append(evidence.Reasons, ReasonIntermittentCandidates)
		}
		return evidence
	}
	evidence.Reasons = append(evidence.Reasons, ReasonStableColoredGeometry)
	if original == nil {
		evidence.Reasons = append(evidence.Reasons, ReasonOriginalUnavailable)
		if !temporal.MotionDiverse {
			evidence.Reasons = append(evidence.Reasons, ReasonNoMotionDiversity)
		}
		return evidence
	}
	if evidence.PresentOriginal || evidence.OverlapFraction >= cfg.MinOverlapFraction {
		evidence.Reasons = append(evidence.Reasons, ReasonPresentOnOriginal)
		return evidence
	}
	evidence.Reasons = append(evidence.Reasons, ReasonAbsentOnOriginal)
	return evidence
}

// componentOverlap restricts the pixel overlap to regions where the proxy
// actually shows the target component, so full-frame color coincidences cannot
// inflate the score.
func componentOverlap(
	component Component,
	proxy sideAnalysis,
	original sideAnalysis,
) float64 {
	paired := minInt(len(proxy.masks), len(original.masks))
	var sum float64
	var counted int
	for i := 0; i < paired; i++ {
		proxyMask, originalMask := proxy.masks[i], original.masks[i]
		if proxyMask == nil || originalMask == nil ||
			i >= len(proxy.frames) || i >= len(original.frames) {
			continue
		}
		scaledOriginal := resizeMaskNearest(originalMask,
			original.frames[i].width, original.frames[i].height,
			proxy.frames[i].width, proxy.frames[i].height)
		sum += maskOverlap(proxyMask, scaledOriginal)
		counted++
	}
	if counted == 0 {
		return 0
	}
	return sum / float64(counted)
}
