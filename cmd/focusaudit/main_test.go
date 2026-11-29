package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEndToEndOnSampleData(t *testing.T) {
	root := findRepoRoot(t)
	pullPath := filepath.Join(root, "examples", "pulls.csv")
	framePath := filepath.Join(root, "examples", "frames.csv")
	lensPath := filepath.Join(root, "examples", "lens.csv")

	pulls, err := readPulls(pullPath)
	if err != nil {
		t.Fatalf("readPulls: %v", err)
	}
	frames, err := readFrames(framePath)
	if err != nil {
		t.Fatalf("readFrames: %v", err)
	}
	spec, err := readLens(lensPath)
	if err != nil {
		t.Fatalf("readLens: %v", err)
	}

	output, err := alignAndAudit(pulls, frames, spec, 0.05, 2)
	if err != nil {
		t.Fatalf("pipeline error: %v", err)
	}
	if output.Summary.TotalPulls != 10 {
		t.Fatalf("expected 10 pulls, got %d", output.Summary.TotalPulls)
	}
	if output.Summary.UnmappedPulls != 2 {
		t.Fatalf("expected 2 unmapped pulls, got %d", output.Summary.UnmappedPulls)
	}

	reasons := map[string]bool{}
	for _, pull := range output.UnmappedPulls {
		reasons[pull.Reason] = true
	}
	if !reasons["outside_frame_range"] || !reasons["no_frame_within_gap"] {
		t.Fatalf("missing unmapped reasons: %v", reasons)
	}

	types := map[string]bool{}
	for _, finding := range output.Findings {
		types[finding.Type] = true
	}
	for _, expected := range []string{"lag", "skipped_step", "breathing_compensation_error", "target_not_reached", "invalid_focus_mark"} {
		if !types[expected] {
			t.Fatalf("missing finding type %s in %v", expected, types)
		}
	}
	if len(output.Summary.InvalidFocusMarkFrames) != 1 {
		t.Fatalf("expected one invalid focus mark frame, got %v", output.Summary.InvalidFocusMarkFrames)
	}
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	directory, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(directory, "go.mod")); err == nil {
			return directory
		}
		parent := filepath.Dir(directory)
		if parent == directory {
			t.Fatal("go.mod not found")
		}
		directory = parent
	}
}
