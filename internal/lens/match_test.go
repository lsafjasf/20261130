package lens

import (
	"math"
	"testing"

	"focusaudit/internal/focusio"
	"focusaudit/internal/testdata"
)

func TestNearestMark(t *testing.T) {
	spec := testdata.SampleLensSpec()

	cases := []struct {
		distance float64
		want     int
	}{
		{1.1, 0},
		{1.4, 1},
		{2.4, 2},
		{4.8, 4},
		{99.0, 4},
	}
	for _, tc := range cases {
		mark, err := NearestMark(spec, tc.distance)
		if err != nil {
			t.Fatalf("NearestMark(%v) error: %v", tc.distance, err)
		}
		if mark.Index != tc.want {
			t.Errorf("NearestMark(%v) = mark %d, want %d", tc.distance, mark.Index, tc.want)
		}
	}
}

func TestNearestMarkInfinity(t *testing.T) {
	spec := testdata.SampleLensSpec()
	mark, err := NearestMark(spec, math.Inf(1))
	if err != nil {
		t.Fatalf("NearestMark infinity error: %v", err)
	}
	if mark.Index != 5 || !math.IsInf(mark.DistanceM, 1) {
		t.Fatalf("expected infinity mark 5, got %+v", mark)
	}
}

func TestStepDistance(t *testing.T) {
	spec := testdata.SampleLensSpec()
	gap, err := StepDistance(spec, 0, 3)
	if err != nil {
		t.Fatalf("StepDistance error: %v", err)
	}
	if gap != 3 {
		t.Fatalf("expected gap 3, got %d", gap)
	}
	if _, err := StepDistance(spec, 0, 99); err == nil {
		t.Fatal("expected unknown mark error")
	}
}

func TestValidateRejectsDuplicateAndBadDistance(t *testing.T) {
	bad := focusio.LensSpec{Marks: []focusio.Mark{
		{Index: 0, DistanceM: 1, ExpectedFocalMM: 35},
		{Index: 0, DistanceM: 2, ExpectedFocalMM: 34},
	}}
	if err := Validate(bad); err == nil {
		t.Fatal("expected duplicate index validation error")
	}

	bad = focusio.LensSpec{Marks: []focusio.Mark{
		{Index: 0, DistanceM: -1, ExpectedFocalMM: 35},
	}}
	if err := Validate(bad); err == nil {
		t.Fatal("expected non-positive distance validation error")
	}
}
