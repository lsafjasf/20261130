package cleanplate

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShotAndFrameIdentityMustMatch(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("clean_wrong_id", makePair(t, dir, "clean", false, false))
	clean.ShotID = "SH999"
	clean.HeadFrame = ptr(1002)
	shot := baseShot(burned, clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("mismatched identity was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonShotIDMismatch)
	requireReason(t, result.Reasons, ReasonHeadFrameMismatch)
}

func TestConformShotIDMismatchRejectsWholeShot(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("clean_v1", makePair(t, dir, "clean", false, false))
	shot := baseShot(burned, clean)
	shot.ConformID = "SH010_OLD"

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("conform ID mismatch was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonShotIDMismatch)
}

func TestDeclaredBurnInOnTextlessIsRejected(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("clean_with_logo", makePair(t, dir, "clean", false, false))
	clean.Overlays = Overlays{Logo: true}
	shot := baseShot(burned, clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	requireReason(t, report.Shots[0].Reasons, ReasonBurnedOverlay)
}

func TestUnknownProvenanceIsRejected(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("maybe_clean", makePair(t, dir, "clean", false, false))
	clean.Provenance = ProvenanceUnknown
	shot := baseShot(burned, clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	requireReason(t, report.Shots[0].Reasons, ReasonUnknownProvenance)
}

func TestIncompleteFramePairFailsClosed(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("clean_incomplete", makePair(t, dir, "clean", false, false))
	clean.Frames.Tail = ""
	shot := baseShot(burned, clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	requireReason(t, report.Shots[0].Reasons, ReasonMissingTailFrame)
	if report.Shots[0].Status != StatusRemake {
		t.Fatalf("incomplete pair was accepted: %+v", report.Shots[0])
	}
}

func TestNoReferenceCannotBeAccepted(t *testing.T) {
	dir := t.TempDir()
	clean := textlessDelivery("clean_without_reference", makePair(t, dir, "clean", false, false))
	shot := baseShot(clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("unverified plate was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonReferenceUnavailable)
	if len(result.Rejected) != 1 || len(result.Rejected[0].Checks) != 2 {
		t.Fatalf("checks should record both failed frame comparisons: %+v", result.Rejected)
	}
}

func TestExplicitReferenceAndRegionMetrics(t *testing.T) {
	dir := t.TempDir()
	ref := makePair(t, dir, "ref", true, false)
	clean := textlessDelivery("clean_explicit_ref", makePair(t, dir, "clean", false, false))
	shot := baseShot(clean)
	shot.Reference = ref

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusReady {
		t.Fatalf("explicit reference plate failed: %+v", result)
	}
	if len(result.Rejected) != 0 {
		t.Fatalf("unexpected rejected deliveries: %+v", result.Rejected)
	}

	rejected := textlessDelivery("wrong_image", makePair(t, dir, "wrong", false, true))
	shot = baseShot(rejected)
	shot.Reference = ref
	report, err = Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	checks := report.Shots[0].Rejected[0].Checks
	if len(checks) != 2 || len(checks[0].Regions) != len(shot.OverlayRegions) {
		t.Fatalf("region metrics missing: %+v", checks)
	}
	if checks[0].Regions[0].ChangedFraction == 0 {
		t.Fatalf("expected changed pixels in subtitle region: %+v", checks[0].Regions[0])
	}
}

func TestManifestRejectsUnknownJSONField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(path, []byte(`{"shots":[],"typo":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadManifest(path); err == nil {
		t.Fatal("unknown field was silently accepted")
	}
}

func TestDuplicateShotIDIsRejected(t *testing.T) {
	shot := baseShot()
	manifest := Manifest{Shots: []Shot{shot, shot}}
	if _, err := Audit(manifest, ".", DefaultConfig()); err == nil {
		t.Fatal("duplicate shot ID was accepted")
	}
}
