package focusio

import (
	"math"
	"strings"
	"testing"
)

func TestParsePulls(t *testing.T) {
	input := strings.NewReader(`pull_id,time_s,from_distance_m,to_distance_m
P1,1.00,1.20,2.40
P2,3.00,,inf
`)
	pulls, err := ParsePulls(input)
	if err != nil {
		t.Fatalf("ParsePulls returned error: %v", err)
	}
	if len(pulls) != 2 {
		t.Fatalf("expected 2 pulls, got %d", len(pulls))
	}
	if pulls[0].ID != "P1" || pulls[0].HasFrom != true {
		t.Fatalf("unexpected first pull: %+v", pulls[0])
	}
	if pulls[1].HasFrom {
		t.Fatalf("expected missing from distance to be flagged")
	}
	if !math.IsInf(pulls[1].ToDistance, 1) {
		t.Fatalf("expected infinity target, got %v", pulls[1].ToDistance)
	}
}

func TestParseFrames(t *testing.T) {
	input := strings.NewReader(`frame,time_s,focus_mark,focal_length_mm
0,0.000,1,34.6
1,0.040,,
2,0.080,2,34.3
`)
	frames, err := ParseFrames(input)
	if err != nil {
		t.Fatalf("ParseFrames returned error: %v", err)
	}
	if len(frames) != 3 {
		t.Fatalf("expected 3 frames, got %d", len(frames))
	}
	if frames[1].FocusMark != -1 {
		t.Fatalf("expected missing mark to be -1, got %d", frames[1].FocusMark)
	}
	if frames[1].HasFocalLength {
		t.Fatalf("expected missing focal length to be flagged")
	}
	if frames[2].FocalLengthMM != 34.3 {
		t.Fatalf("unexpected focal length: %v", frames[2].FocalLengthMM)
	}
}

func TestParseFramesRejectsDuplicateNumbers(t *testing.T) {
	input := strings.NewReader(`frame,time_s,focus_mark,focal_length_mm
0,0.000,1,34.6
0,0.040,1,34.6
`)
	if _, err := ParseFrames(input); err == nil {
		t.Fatal("expected duplicate frame number to be rejected")
	}
}

func TestParseLensSpec(t *testing.T) {
	input := strings.NewReader(`# default_tolerance_mm=0.25
mark_index,distance_m,label,expected_focal_mm,focal_tolerance_mm
0,1.0,near,35.0,
1,inf,far,33.7,0.4
`)
	spec, err := ParseLensSpec(input, "test-lens")
	if err != nil {
		t.Fatalf("ParseLensSpec returned error: %v", err)
	}
	if spec.DefaultToleranceMM != 0.25 {
		t.Fatalf("default tolerance not parsed: %v", spec.DefaultToleranceMM)
	}
	if spec.Marks[0].FocalToleranceMM != 0.25 {
		t.Fatalf("expected fallback tolerance, got %v", spec.Marks[0].FocalToleranceMM)
	}
	if !math.IsInf(spec.Marks[1].DistanceM, 1) {
		t.Fatalf("expected infinity mark distance")
	}
	if spec.Marks[1].FocalToleranceMM != 0.4 {
		t.Fatalf("explicit tolerance not preserved: %v", spec.Marks[1].FocalToleranceMM)
	}
}

func TestParseLensSpecRejectsMissingTolerance(t *testing.T) {
	input := strings.NewReader(`mark_index,distance_m,expected_focal_mm
0,1.0,35.0
`)
	if _, err := ParseLensSpec(input, "test-lens"); err == nil {
		t.Fatal("expected missing tolerance without default to be rejected")
	}
}
