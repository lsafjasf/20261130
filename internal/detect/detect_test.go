package detect

import (
	"testing"

	"focusaudit/internal/align"
	"focusaudit/internal/focusio"
	"focusaudit/internal/testdata"
)

func runDetection(t *testing.T, pulls []focusio.PullEvent, frames []focusio.Frame) Report {
	t.Helper()
	spec := testdata.SampleLensSpec()
	alignment, err := align.Align(pulls, frames, align.Config{MaxGapSeconds: 0.05})
	if err != nil {
		t.Fatalf("Align error: %v", err)
	}
	report, err := Run(pulls, frames, spec, alignment, Config{MaxLagFrames: 2})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	return report
}

func hasFinding(report Report, findingType string) bool {
	for _, finding := range report.Findings {
		if finding.Type == findingType {
			return true
		}
	}
	return false
}

func TestDetectLagAndSkip(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("P1", 1.0, 1.5, 2.5)}
	frames := []focusio.Frame{
		testdata.Frame(25, 1),
		testdata.Frame(26, 0), // wrong direction
		testdata.Frame(27, 0),
		testdata.Frame(28, 2), // 0 -> 2 skips mark 1; settles 3 frames after anchor
		testdata.Frame(29, 2),
	}
	report := runDetection(t, pulls, frames)
	if !hasFinding(report, TypeLag) {
		t.Fatalf("expected lag finding, got %+v", report.Findings)
	}
	if !hasFinding(report, TypeSkip) {
		t.Fatalf("expected skipped step finding, got %+v", report.Findings)
	}
}

func TestDetectTargetNotReached(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("P1", 1.0, 2.5, 1.0)}
	frames := []focusio.Frame{
		testdata.Frame(25, 2),
		testdata.Frame(26, 1), // nearest mark to 1.0 is mark 0, so target never reached
		testdata.Frame(27, 1),
	}
	report := runDetection(t, pulls, frames)
	if !hasFinding(report, TypeTargetMismatch) {
		t.Fatalf("expected target_not_reached finding, got %+v", report.Findings)
	}
}

func TestDetectBreathingCompensation(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("P1", 1.0, 1.5, 1.5)}
	good := testdata.Frame(25, 1)
	bad := testdata.Frame(26, 1)
	bad.FocalLengthMM = 34.6 + 1.0 // 1.0mm deviation exceeds 0.3mm tolerance
	frames := []focusio.Frame{good, bad}
	report := runDetection(t, pulls, frames)
	if !hasFinding(report, TypeBreathing) {
		t.Fatalf("expected breathing finding, got %+v", report.Findings)
	}
}

func TestDetectInvalidFocusMark(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("P1", 1.0, 1.5, 2.5)}
	frames := []focusio.Frame{
		testdata.Frame(25, 1),
		{Number: 26, TimeSeconds: 1.04, FocusMark: 99, FocalLengthMM: 34, HasFocalLength: true},
		testdata.Frame(27, 2),
	}
	report := runDetection(t, pulls, frames)
	if !hasFinding(report, TypeInvalidMark) {
		t.Fatalf("expected invalid mark finding, got %+v", report.Findings)
	}
	if len(report.InvalidFrames) != 1 || report.InvalidFrames[0] != 26 {
		t.Fatalf("invalid frames not tracked: %v", report.InvalidFrames)
	}
}

func TestCleanSequenceProducesNoFindings(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("P1", 1.0, 1.5, 2.5)}
	frames := []focusio.Frame{
		testdata.Frame(25, 1),
		testdata.Frame(26, 2),
		testdata.Frame(27, 2),
	}
	report := runDetection(t, pulls, frames)
	if len(report.Findings) != 0 {
		t.Fatalf("expected no findings for clean sequence, got %+v", report.Findings)
	}
}
