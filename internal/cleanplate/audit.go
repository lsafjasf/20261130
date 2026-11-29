package cleanplate

import (
	"path/filepath"
	"strings"
)

// Audit evaluates every shot in the manifest. baseDir resolves relative frame
// paths; pass the manifest's directory for normal command-line use.
func Audit(manifest Manifest, baseDir string, cfg Config) (Report, error) {
	if err := validateConfig(cfg); err != nil {
		return Report{}, err
	}
	if err := validateManifest(manifest); err != nil {
		return Report{}, err
	}
	if baseDir == "" {
		baseDir = "."
	}

	report := Report{FrameRate: manifest.FrameRate, Shots: make([]ShotResult, 0, len(manifest.Shots))}
	for _, shot := range manifest.Shots {
		result := auditShot(shot, baseDir, cfg)
		report.Shots = append(report.Shots, result)
		report.Summary.Shots++
		if result.Status == StatusRemake {
			report.Summary.MustRemake++
			report.RemakeIDs = append(report.RemakeIDs, result.ID)
		} else {
			report.Summary.Ready++
		}
	}
	return report, nil
}

func auditShot(shot Shot, baseDir string, cfg Config) ShotResult {
	conformID := shot.ConformID
	if conformID == "" {
		conformID = shot.ID
	}
	result := ShotResult{ID: shot.ID, ConformID: conformID}
	coreReasons := reasonSet{}
	if conformID != shot.ID {
		coreReasons.add(ReasonShotIDMismatch)
	}

	reference, hasReference := chooseReference(shot)
	burnedPairs := burnedFramePairs(shot, baseDir)
	for _, delivery := range shot.Deliveries {
		reasons, checks := auditDelivery(shot, conformID, delivery, reference, hasReference, burnedPairs, baseDir, cfg)
		for _, reason := range coreReasons.list() {
			reasons.add(reason)
		}
		if len(reasons.list()) == 0 {
			result.Accepted = append(result.Accepted, delivery.Name)
			continue
		}
		result.Rejected = append(result.Rejected, Rejection{
			Delivery: delivery.Name,
			Reasons:  reasons.list(),
			Checks:   checks,
		})
	}

	if len(result.Accepted) > 0 {
		result.Status = StatusReady
		return result
	}

	reasons := reasonSet{}
	for _, reason := range coreReasons.list() {
		reasons.add(reason)
	}
	hasTextless := false
	onlyBurned := len(shot.Deliveries) > 0
	for _, delivery := range shot.Deliveries {
		if delivery.Kind == KindTextless {
			hasTextless = true
		}
		if delivery.Kind != KindBurnedIn {
			onlyBurned = false
		}
	}
	if !hasTextless {
		reasons.add(ReasonMissingTextless)
	}
	if onlyBurned {
		reasons.add(ReasonOnlyBurnedSources)
	}
	for _, rejected := range result.Rejected {
		for _, reason := range rejected.Reasons {
			reasons.add(reason)
		}
	}
	reasons.add(ReasonNoAcceptableTextless)
	result.Status = StatusRemake
	result.Reasons = reasons.list()
	return result
}

func auditDelivery(
	shot Shot,
	conformID string,
	delivery Delivery,
	reference FramePair,
	hasReference bool,
	burnedPairs []burnedPair,
	baseDir string,
	cfg Config,
) (reasonSet, []FrameCheck) {
	reasons := reasonSet{}
	var checks []FrameCheck

	if delivery.ShotID == "" {
		reasons.add(ReasonMissingShotID)
	} else if delivery.ShotID != conformID {
		reasons.add(ReasonShotIDMismatch)
	}
	if delivery.Kind != KindTextless {
		if delivery.Kind == KindBurnedIn {
			reasons.add(ReasonBurnedIn)
		} else {
			reasons.add(ReasonNotTextless)
		}
		return reasons, checks
	}
	if delivery.Overlays.present() {
		reasons.add(ReasonBurnedOverlay)
	}
	switch delivery.Provenance {
	case ProvenanceCameraOriginal, ProvenanceCleanRender:
	case ProvenanceBurnedSource:
		reasons.add(ReasonBurnedSource)
	case ProvenanceRetouched:
		reasons.add(ReasonRetouchedSource)
	default:
		reasons.add(ReasonUnknownProvenance)
	}
	operation := strings.ToLower(strings.TrimSpace(delivery.Operation))
	if (operation != "" && operation != "none") || strings.TrimSpace(delivery.DerivedFrom) != "" {
		reasons.add(ReasonRetouchedSource)
	}

	if shot.HeadFrame == nil || shot.TailFrame == nil {
		reasons.add(ReasonFrameIDsUnavailable)
		return reasons, checks
	}
	if delivery.HeadFrame == nil || *delivery.HeadFrame != *shot.HeadFrame {
		reasons.add(ReasonHeadFrameMismatch)
	}
	if delivery.TailFrame == nil || *delivery.TailFrame != *shot.TailFrame {
		reasons.add(ReasonTailFrameMismatch)
	}
	if delivery.Frames.Head == "" || delivery.Frames.Tail == "" {
		if delivery.Frames.Head == "" {
			reasons.add(ReasonMissingHeadFrame)
		}
		if delivery.Frames.Tail == "" {
			reasons.add(ReasonMissingTailFrame)
		}
		return reasons, checks
	}
	if !hasReference {
		reasons.add(ReasonReferenceUnavailable)
		checks = append(checks,
			FrameCheck{
				Position:  "head",
				Reference: reference.Head,
				Candidate: delivery.Frames.Head,
				Error:     "no matching reference frame",
			},
			FrameCheck{
				Position:  "tail",
				Reference: reference.Tail,
				Candidate: delivery.Frames.Tail,
				Error:     "no matching reference frame",
			},
		)
		return reasons, checks
	}

	headCheck, head, candidateHead, ok := compareOneFrame(
		"head", reference.Head, delivery.Frames.Head, shot.OverlayRegions, baseDir, cfg, &reasons,
	)
	if ok {
		if head.width != candidateHead.width || head.height != candidateHead.height {
			reasons.add(ReasonDimensionMismatch)
		} else if headCheck.Mismatch {
			reasons.add(ReasonHeadPictureMismatch)
		}
	}
	checks = append(checks, headCheck)

	tailCheck, tail, candidateTail, tailOK := compareOneFrame(
		"tail", reference.Tail, delivery.Frames.Tail, shot.OverlayRegions, baseDir, cfg, &reasons,
	)
	if tailOK {
		if tail.width != candidateTail.width || tail.height != candidateTail.height {
			reasons.add(ReasonDimensionMismatch)
		} else if tailCheck.Mismatch {
			reasons.add(ReasonTailPictureMismatch)
		}
	}
	checks = append(checks, tailCheck)

	if ok && tailOK {
		for _, burned := range burnedPairs {
			if candidateHead.digest == burned.headDigest && candidateTail.digest == burned.tailDigest {
				reasons.add(ReasonDuplicateOfBurned)
				break
			}
		}
	}
	return reasons, checks
}

func compareOneFrame(
	position string,
	referencePath string,
	candidatePath string,
	regions []Region,
	baseDir string,
	cfg Config,
	reasons *reasonSet,
) (FrameCheck, loadedFrame, loadedFrame, bool) {
	check := FrameCheck{Position: position, Reference: referencePath, Candidate: candidatePath}
	if referencePath == "" {
		check.Error = "reference frame path is empty"
		reasons.add(ReasonReferenceUnavailable)
		return check, loadedFrame{}, loadedFrame{}, false
	}
	if candidatePath == "" {
		check.Error = "candidate frame path is empty"
		reasons.add(ReasonCandidateUnreadable)
		return check, loadedFrame{}, loadedFrame{}, false
	}
	ref, err := loadFrame(resolvePath(baseDir, referencePath))
	if err != nil {
		check.Error = err.Error()
		reasons.add(ReasonReferenceUnreadable)
		return check, loadedFrame{}, loadedFrame{}, false
	}
	candidate, err := loadFrame(resolvePath(baseDir, candidatePath))
	if err != nil {
		check.Error = err.Error()
		reasons.add(ReasonCandidateUnreadable)
		return check, loadedFrame{}, loadedFrame{}, false
	}
	return compareFrames(position, ref, candidate, regions, cfg), ref, candidate, true
}

func chooseReference(shot Shot) (FramePair, bool) {
	if shot.Reference.Head != "" && shot.Reference.Tail != "" {
		return shot.Reference, true
	}
	for _, delivery := range shot.Deliveries {
		if delivery.Kind != KindBurnedIn || delivery.Frames.Head == "" || delivery.Frames.Tail == "" {
			continue
		}
		if deliveryFramesMatch(delivery, shot) {
			return delivery.Frames, true
		}
	}
	return FramePair{}, false
}

func deliveryFramesMatch(delivery Delivery, shot Shot) bool {
	if shot.HeadFrame == nil || shot.TailFrame == nil {
		return false
	}
	return delivery.HeadFrame != nil && delivery.TailFrame != nil &&
		*delivery.HeadFrame == *shot.HeadFrame && *delivery.TailFrame == *shot.TailFrame
}

type burnedPair struct {
	headDigest [32]byte
	tailDigest [32]byte
}

func burnedFramePairs(shot Shot, baseDir string) []burnedPair {
	var pairs []burnedPair
	for _, delivery := range shot.Deliveries {
		if delivery.Kind != KindBurnedIn || delivery.Frames.Head == "" || delivery.Frames.Tail == "" {
			continue
		}
		head, headErr := fileDigest(resolvePath(baseDir, delivery.Frames.Head))
		tail, tailErr := fileDigest(resolvePath(baseDir, delivery.Frames.Tail))
		if headErr == nil && tailErr == nil {
			pairs = append(pairs, burnedPair{headDigest: head, tailDigest: tail})
		}
	}
	return pairs
}

func resolvePath(baseDir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(baseDir, path)
}

type reasonSet struct {
	ordered []Reason
	seen    map[Reason]struct{}
}

func (s *reasonSet) add(reason Reason) {
	if s.seen == nil {
		s.seen = make(map[Reason]struct{})
	}
	if _, exists := s.seen[reason]; exists {
		return
	}
	s.seen[reason] = struct{}{}
	s.ordered = append(s.ordered, reason)
}

func (s *reasonSet) list() []Reason {
	return append([]Reason(nil), s.ordered...)
}

func formatReasons(reasons []Reason) string {
	parts := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		parts = append(parts, string(reason))
	}
	return strings.Join(parts, ", ")
}
