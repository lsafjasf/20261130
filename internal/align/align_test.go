package align

import (
	"testing"

	"focusaudit/internal/focusio"
	"focusaudit/internal/testdata"
)

func TestAlignWindowsAndAnchor(t *testing.T) {
	pulls := []focusio.PullEvent{
		testdata.Pull("P1", 1.0, 1.5, 2.5),
		testdata.Pull("P2", 2.0, 2.5, 1.0),
	}
	frames := []focusio.Frame{
		testdata.Frame(25, 1),
		testdata.Frame(26, 2),
		testdata.Frame(50, 2),
		testdata.Frame(51, 0),
		testdata.Frame(75, 0),
	}

	result, err := Align(pulls, frames, Config{MaxGapSeconds: 0.05})
	if err != nil {
		t.Fatalf("Align error: %v", err)
	}
	if len(result.Pulls) != 2 {
		t.Fatalf("expected 2 alignments, got %d", len(result.Pulls))
	}
	if !result.Pulls[0].Mapped || result.Pulls[0].AnchorFrame.Number != 25 {
		t.Fatalf("P1 should anchor to frame 25: %+v", result.Pulls[0])
	}
	if !result.Pulls[1].Mapped || result.Pulls[1].AnchorFrame.Number != 50 {
		t.Fatalf("P2 should anchor to frame 50: %+v", result.Pulls[1])
	}
	if result.Windows[0].EndIndex != result.Windows[1].StartIndex {
		t.Fatalf("windows must partition frames without overlap: %+v", result.Windows)
	}
	if result.FramePull[26] != "P1" || result.FramePull[51] != "P2" {
		t.Fatalf("frame ownership wrong: %v", result.FramePull)
	}
}

func TestAlignOutsideFrameRange(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("LATE", 99.0, 1.0, 2.5)}
	frames := []focusio.Frame{testdata.Frame(0, 1), testdata.Frame(1, 1)}
	result, err := Align(pulls, frames, Config{MaxGapSeconds: 0.05})
	if err != nil {
		t.Fatalf("Align error: %v", err)
	}
	if result.Pulls[0].Mapped {
		t.Fatal("late pull must not be mapped")
	}
	if result.Pulls[0].UnmappedReason != ReasonOutsideRange {
		t.Fatalf("unexpected reason: %s", result.Pulls[0].UnmappedReason)
	}
}

func TestAlignNoFrameWithinGap(t *testing.T) {
	pulls := []focusio.PullEvent{testdata.Pull("GAP", 1.0, 1.0, 2.5)}
	frames := []focusio.Frame{
		{Number: 0, TimeSeconds: 0.8, FocusMark: 1},
		{Number: 9, TimeSeconds: 1.2, FocusMark: 2},
	}
	result, err := Align(pulls, frames, Config{MaxGapSeconds: 0.05})
	if err != nil {
		t.Fatalf("Align error: %v", err)
	}
	if result.Pulls[0].Mapped {
		t.Fatal("pull inside range but far from any frame must not map")
	}
	if result.Pulls[0].UnmappedReason != ReasonNoAnchor {
		t.Fatalf("unexpected reason: %s", result.Pulls[0].UnmappedReason)
	}
}

func TestAlignRejectsInvalidConfig(t *testing.T) {
	if _, err := Align(nil, nil, Config{}); err == nil {
		t.Fatal("expected error for empty inputs")
	}
	if _, err := Align(
		[]focusio.PullEvent{testdata.Pull("P1", 1, 1, 2)},
		[]focusio.Frame{testdata.Frame(25, 1)},
		Config{MaxGapSeconds: -1},
	); err == nil {
		t.Fatal("expected error for negative gap")
	}
}
