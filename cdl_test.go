package cdlscope

import (
	"errors"
	"math"
	"testing"
)

func testScope() Scope {
	return Scope{Scene: "S01", SourceID: "CAM_A"}
}

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) < 1e-9
}

func TestApplyIdentity(t *testing.T) {
	cdl := NewCDL("identity", testScope())
	input := RGB{0.25, 0.5, 0.75}

	got, err := cdl.Apply(input)
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	for channel := range input {
		if !almostEqual(got[channel], input[channel]) {
			t.Fatalf("Apply() = %v, want %v", got, input)
		}
	}
}

func TestApplySlopePowerAndClamp(t *testing.T) {
	cdl := NewCDL("contrast", testScope())
	cdl.Slope = RGB{2, 2, 2}
	cdl.Power = RGB{2, 2, 2}

	got, err := cdl.Apply(RGB{0.25, 0.5, 0.75})
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	want := RGB{0.25, 1, 1}
	for channel := range want {
		if !almostEqual(got[channel], want[channel]) {
			t.Fatalf("Apply() = %v, want %v", got, want)
		}
	}
}

func TestApplySaturation(t *testing.T) {
	cdl := NewCDL("desaturate", testScope())
	cdl.Saturation = 0

	got, err := cdl.Apply(RGB{0.2, 0.4, 0.6})
	if err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
	wantLuma := 0.2126*0.2 + 0.7152*0.4 + 0.0722*0.6
	for channel := range got {
		if !almostEqual(got[channel], wantLuma) {
			t.Fatalf("Apply() = %v, want luma %v", got, wantLuma)
		}
	}
}

func TestApplyRejectsInvalidGrade(t *testing.T) {
	cdl := NewCDL("bad-power", testScope())
	cdl.Power = RGB{1, 0, 1}

	_, err := cdl.Apply(RGB{0.5, 0.5, 0.5})
	if err == nil {
		t.Fatal("Apply() error = nil, want validation error")
	}
}

func TestCDLValidateRejectsInvalidScope(t *testing.T) {
	cdl := NewCDL("no-source", Scope{Scene: "S01"})
	err := cdl.Validate()
	if !errors.Is(err, ErrScopeMissingSourceID) {
		t.Fatalf("Validate() error = %v, want ErrScopeMissingSourceID", err)
	}
}
