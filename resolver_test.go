package cdlscope

import (
	"errors"
	"testing"
)

func frame(value int64) *int64 {
	return &value
}

func TestResolveRejectsShotWithoutSourceID(t *testing.T) {
	cdl := NewCDL("grade-a", Scope{Scene: "S01", SourceID: "CAM_A"})
	shot := Shot{ID: "clip-001", Scene: "S01"}

	_, err := Resolve(shot, []CDL{cdl})
	if !errors.Is(err, ErrMissingSourceID) {
		t.Fatalf("Resolve() error = %v, want ErrMissingSourceID", err)
	}
}

func TestNewResolverRejectsGlobalLookingScopes(t *testing.T) {
	tests := []struct {
		name  string
		scope Scope
		want  error
	}{
		{
			name:  "missing source",
			scope: Scope{Scene: "S01"},
			want:  ErrScopeMissingSourceID,
		},
		{
			name:  "source only",
			scope: Scope{SourceID: "CAM_A"},
			want:  ErrScopeNotSpecific,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := NewResolver([]CDL{NewCDL("grade", test.scope)})
			if !errors.Is(err, test.want) {
				t.Fatalf("NewResolver() error = %v, want %v", err, test.want)
			}
		})
	}
}

func TestResolveDoesNotCrossScene(t *testing.T) {
	cdl := NewCDL("scene-1", Scope{Scene: "S01", SourceID: "CAM_A"})
	shot := Shot{ID: "clip-002", Scene: "S02", SourceID: "CAM_A"}

	_, err := Resolve(shot, []CDL{cdl})
	if !errors.Is(err, ErrNoMatch) {
		t.Fatalf("Resolve() error = %v, want ErrNoMatch", err)
	}
}

func TestResolveDoesNotCrossSource(t *testing.T) {
	cdl := NewCDL("cam-a", Scope{Scene: "S01", SourceID: "CAM_A"})
	shot := Shot{ID: "clip-003", Scene: "S01", SourceID: "CAM_B"}

	_, err := Resolve(shot, []CDL{cdl})
	if !errors.Is(err, ErrNoMatch) {
		t.Fatalf("Resolve() error = %v, want ErrNoMatch", err)
	}
}

func TestResolveChoosesMostSpecificScope(t *testing.T) {
	sceneOnly := NewCDL("scene-grade", Scope{Scene: "S01", SourceID: "CAM_A"})
	shotGrade := NewCDL("shot-grade", Scope{
		Scene:    "S01",
		Shot:     "010",
		SourceID: "CAM_A",
	})
	shot := Shot{ID: "clip-004", Scene: "S01", ShotCode: "010", SourceID: "CAM_A"}

	assignment, err := Resolve(shot, []CDL{sceneOnly, shotGrade})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if assignment.CDLID != "shot-grade" {
		t.Fatalf("Resolve() CDL = %q, want shot-grade", assignment.CDLID)
	}
}

func TestResolveReferenceFrameAndCoverage(t *testing.T) {
	cdl := NewCDL("frames", Scope{
		Scene:    "S01",
		SourceID: "CAM_A",
		Frames:   []FrameRange{{Start: 100, End: 110}},
	})
	tests := []struct {
		name string
		shot Shot
		want bool
	}{
		{
			name: "reference frame inside scope",
			shot: Shot{
				ID: "ref-hit", Scene: "S01", SourceID: "CAM_A",
				ReferenceFrame: frame(105),
			},
			want: true,
		},
		{
			name: "shot coverage overlaps scope",
			shot: Shot{
				ID: "range-hit", Scene: "S01", SourceID: "CAM_A",
				Frames: []FrameRange{{Start: 105, End: 130}},
			},
			want: true,
		},
		{
			name: "reference frame outside scope",
			shot: Shot{
				ID: "ref-miss", Scene: "S01", SourceID: "CAM_A",
				ReferenceFrame: frame(111),
				Frames:         []FrameRange{{Start: 111, End: 130}},
			},
			want: false,
		},
		{
			name: "no frame metadata",
			shot: Shot{
				ID: "frames-missing", Scene: "S01", SourceID: "CAM_A",
			},
			want: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Resolve(test.shot, []CDL{cdl})
			if test.want && err != nil {
				t.Fatalf("Resolve() error = %v, want match", err)
			}
			if !test.want && !errors.Is(err, ErrNoMatch) {
				t.Fatalf("Resolve() error = %v, want ErrNoMatch", err)
			}
		})
	}
}

func TestResolveRejectsAmbiguousScopes(t *testing.T) {
	scope := Scope{Scene: "S01", SourceID: "CAM_A"}
	cdls := []CDL{NewCDL("grade-a", scope), NewCDL("grade-b", scope)}
	shot := Shot{ID: "clip-005", Scene: "S01", SourceID: "CAM_A"}

	_, err := Resolve(shot, cdls)
	if !errors.Is(err, ErrAmbiguousMatch) {
		t.Fatalf("Resolve() error = %v, want ErrAmbiguousMatch", err)
	}
}

func TestPlanLeavesUnsafeShotsUnmatched(t *testing.T) {
	cdls := []CDL{
		NewCDL("scene-1", Scope{Scene: "S01", SourceID: "CAM_A"}),
		NewCDL("scene-2", Scope{Scene: "S02", SourceID: "CAM_B"}),
	}
	shots := []Shot{
		{ID: "good-1", Scene: "S01", SourceID: "CAM_A"},
		{ID: "missing-source", Scene: "S02"},
		{ID: "wrong-scene", Scene: "S03", SourceID: "CAM_B"},
	}

	plan, err := ResolvePlan(shots, cdls)
	if err != nil {
		t.Fatalf("ResolvePlan() error = %v", err)
	}
	if len(plan.Assignments) != 1 || plan.Assignments[0].ShotID != "good-1" {
		t.Fatalf("assignments = %+v, want only good-1", plan.Assignments)
	}
	if len(plan.Unmatched) != 2 {
		t.Fatalf("unmatched = %+v, want 2 entries", plan.Unmatched)
	}
	if plan.Unmatched[0].Code != "missing_source_id" {
		t.Fatalf("first unmatched code = %q, want missing_source_id", plan.Unmatched[0].Code)
	}
	if plan.Unmatched[1].Code != "no_match" {
		t.Fatalf("second unmatched code = %q, want no_match", plan.Unmatched[1].Code)
	}
}
