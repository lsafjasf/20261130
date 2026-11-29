package safeframe

func decideVerdict(
	proxy sideAnalysis,
	original *sideAnalysis,
	components []ComponentEvidence,
	metadata MetadataEvidence,
	cfg Config,
) (Verdict, []Reason) {
	reasons := make([]Reason, 0)

	if proxy.decodeOK < cfg.MinSamples {
		reasons = append(reasons, ReasonFrameDecodeFailed)
		if original == nil {
			reasons = append(reasons, ReasonOriginalUnavailable)
		}
		return VerdictReview, reasons
	}

	if original != nil && original.decodeOK >= cfg.MinSamples &&
		original.decodeOK != proxy.decodeOK {
		reasons = append(reasons, ReasonSampleCountMismatch)
	}
	if original == nil {
		reasons = append(reasons, ReasonOriginalUnavailable)
	}
	reasons = append(reasons, metadata.Signals...)

	var baked, intermittent, realContent bool
	for _, component := range components {
		if !component.PresentProxy {
			proxyPresent, _ := presentCount(component.ProxySamples, component.Component)
			if proxyPresent > 0 {
				intermittent = true
			}
			continue
		}
		switch {
		case containsReason(component.Reasons, ReasonPresentOnOriginal):
			realContent = true
		case containsReason(component.Reasons, ReasonAbsentOnOriginal):
			if component.Temporal.StableFractionPass {
				baked = true
			} else {
				intermittent = true
			}
		case containsReason(component.Reasons, ReasonOriginalUnavailable):
			intermittent = true
		}
	}

	switch {
	case baked:
		return VerdictBaked, uniqueReasons(collectBakedReasons(components, reasons))
	case realContent && !intermittent:
		return VerdictClean, uniqueReasons(collectCleanReasons(components, reasons))
	case realContent && intermittent:
		return VerdictReview, uniqueReasons(append(reasons, reviewReasons(components)...))
	case intermittent:
		return VerdictReview, uniqueReasons(append(reasons, reviewReasons(components)...))
	default:
		return VerdictClean, uniqueReasons(append(reasons, ReasonNoCandidatePixels))
	}
}

func reviewReasons(components []ComponentEvidence) []Reason {
	reasons := make([]Reason, 0)
	for _, component := range components {
		proxyPresent, _ := presentCount(component.ProxySamples, component.Component)
		switch {
		case proxyPresent == 0:
			continue
		case component.PresentProxy &&
			containsReason(component.Reasons, ReasonOriginalUnavailable):
			reasons = append(reasons, ReasonOriginalUnavailable)
		default:
			reasons = append(reasons, ReasonIntermittentCandidates)
		}
	}
	return reasons
}

func containsReason(reasons []Reason, target Reason) bool {
	for _, reason := range reasons {
		if reason == target {
			return true
		}
	}
	return false
}

func uniqueReasons(reasons []Reason) []Reason {
	seen := make(map[Reason]struct{}, len(reasons))
	out := make([]Reason, 0, len(reasons))
	for _, reason := range reasons {
		if _, ok := seen[reason]; ok {
			continue
		}
		seen[reason] = struct{}{}
		out = append(out, reason)
	}
	return out
}

func collectBakedReasons(components []ComponentEvidence, base []Reason) []Reason {
	reasons := append([]Reason{}, base...)
	for _, component := range components {
		if component.PresentProxy &&
			containsReason(component.Reasons, ReasonAbsentOnOriginal) {
			reasons = append(reasons, component.Reasons...)
		}
	}
	return reasons
}

func collectCleanReasons(components []ComponentEvidence, base []Reason) []Reason {
	reasons := append([]Reason{}, base...)
	for _, component := range components {
		if component.PresentProxy {
			reasons = append(reasons, component.Reasons...)
		}
	}
	return reasons
}
