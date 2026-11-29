package conform

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAnalyzeKeepsSameShotDistinctByAllLayers(t *testing.T) {
	root := t.TempDir()
	sourceA := writeTestFile(t, filepath.Join(root, "sources", "a.mov"), "source a")
	sourceB := writeTestFile(t, filepath.Join(root, "sources", "b.mov"), "source b")
	renderA := writeTestFile(t, filepath.Join(root, "renders", "a", "beauty.exr"), "render a")
	renderB := writeTestFile(t, filepath.Join(root, "renders", "b", "beauty.exr"), "render b")
	renderC := writeTestFile(t, filepath.Join(root, "renders", "c", "beauty.exr"), "render c")
	destination := filepath.Join(root, "published")

	report, err := Analyze(Manifest{
		Destination: destination,
		Renders: []Render{
			{Label: "a", ShotName: "SH010", Version: "v1", StartFrame: 1001, EndFrame: 1010, SourceMedia: sourceA, File: renderA},
			{Label: "b", ShotName: "SH010", Version: "V001", StartFrame: 1011, EndFrame: 1020, SourceMedia: sourceB, File: renderB},
			{Label: "c", ShotName: "SH010", Version: "v001", StartFrame: 1001, EndFrame: 1010, SourceMedia: sourceB, File: renderC},
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		t.Fatalf("expected unique report, got: %+v", report.Unmatched)
	}
	if report.Summary.Unique != 3 || report.Summary.ToCopy != 3 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	if report.Renders[0].Version != "v001" || report.Renders[1].Version != "v001" {
		t.Fatalf("versions were not normalized: %#v", report.Renders)
	}
	if report.Renders[0].Destination == report.Renders[1].Destination ||
		report.Renders[0].Destination == report.Renders[2].Destination ||
		report.Renders[1].Destination == report.Renders[2].Destination {
		t.Fatal("distinct identities must have distinct default destinations")
	}

	summary, err := Apply(context.Background(), report)
	if err != nil {
		t.Fatal(err)
	}
	if summary.Copied != 3 || summary.Skipped != 0 {
		t.Fatalf("unexpected apply summary: %+v", summary)
	}
	for index, render := range []string{renderA, renderB, renderC} {
		got, err := os.ReadFile(report.Renders[index].Destination)
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(render)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(want) {
			t.Fatalf("destination %d has wrong content", index)
		}
	}

	second, err := Analyze(Manifest{
		Destination: destination,
		Renders: []Render{
			{Label: "a", ShotName: "SH010", Version: "v1", StartFrame: 1001, EndFrame: 1010, SourceMedia: sourceA, File: renderA},
			{Label: "b", ShotName: "SH010", Version: "V001", StartFrame: 1011, EndFrame: 1020, SourceMedia: sourceB, File: renderB},
			{Label: "c", ShotName: "SH010", Version: "v001", StartFrame: 1001, EndFrame: 1010, SourceMedia: sourceB, File: renderC},
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	secondSummary, err := Apply(context.Background(), second)
	if err != nil {
		t.Fatal(err)
	}
	if secondSummary.Copied != 0 || secondSummary.Skipped != 3 {
		t.Fatalf("second apply should be idempotent: %+v", secondSummary)
	}
}

func TestAnalyzeListsEveryDuplicateIdentityAsAmbiguous(t *testing.T) {
	root := t.TempDir()
	source := writeTestFile(t, filepath.Join(root, "source.mov"), "same source")
	renderA := writeTestFile(t, filepath.Join(root, "dir_a", "beauty.exr"), "render a")
	renderB := writeTestFile(t, filepath.Join(root, "dir_b", "beauty.exr"), "render b")

	report, err := Analyze(Manifest{
		Destination: filepath.Join(root, "published"),
		Renders: []Render{
			{Label: "a", ShotName: "SH010", Version: "v001", StartFrame: 1, EndFrame: 24, SourceMedia: source, File: renderA},
			{Label: "b", ShotName: "SH010", Version: "V1", StartFrame: 1, EndFrame: 24, SourceMedia: source, File: renderB},
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.OK {
		t.Fatal("duplicate identity must block publication")
	}
	if report.Summary.Ambiguous != 2 || len(report.Unmatched) != 2 {
		t.Fatalf("all duplicate renders must be listed: %+v", report)
	}
	for _, result := range report.Renders {
		if result.Status != StatusAmbiguous {
			t.Fatalf("render #%d status = %s, want ambiguous", result.Index, result.Status)
		}
	}
	if len(report.Conflicts) != 1 || report.Conflicts[0].Kind != "duplicate_identity" {
		t.Fatalf("unexpected conflicts: %+v", report.Conflicts)
	}
	if _, err := Apply(context.Background(), report); !errors.Is(err, ErrBatchNotUnique) {
		t.Fatalf("Apply error = %v, want ErrBatchNotUnique", err)
	}
}

func TestAnalyzeRejectsTwoIdentitiesWithOneDestination(t *testing.T) {
	root := t.TempDir()
	sourceA := writeTestFile(t, filepath.Join(root, "a.mov"), "source a")
	sourceB := writeTestFile(t, filepath.Join(root, "b.mov"), "source b")
	renderA := writeTestFile(t, filepath.Join(root, "a.exr"), "render a")
	renderB := writeTestFile(t, filepath.Join(root, "b.exr"), "render b")
	sharedDestination := filepath.Join(root, "published", "same.exr")

	report, err := Analyze(Manifest{
		Destination: filepath.Join(root, "published"),
		Renders: []Render{
			{ShotName: "SH010", Version: "v1", StartFrame: 1, EndFrame: 10, SourceMedia: sourceA, File: renderA, Destination: sharedDestination},
			{ShotName: "SH010", Version: "v1", StartFrame: 11, EndFrame: 20, SourceMedia: sourceB, File: renderB, Destination: sharedDestination},
		},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.OK || len(report.Conflicts) != 1 {
		t.Fatalf("expected one destination collision: %+v", report)
	}
	if report.Conflicts[0].Kind != "destination_collision" {
		t.Fatalf("conflict kind = %q", report.Conflicts[0].Kind)
	}
	for _, result := range report.Renders {
		if result.Status != StatusConflict {
			t.Fatalf("render #%d status = %s, want conflict", result.Index, result.Status)
		}
	}
}

func TestAnalyzeNeverOverwritesDifferentExistingDestination(t *testing.T) {
	root := t.TempDir()
	source := writeTestFile(t, filepath.Join(root, "source.mov"), "source")
	render := writeTestFile(t, filepath.Join(root, "render.exr"), "new render")
	manifest := Manifest{
		Destination: filepath.Join(root, "published"),
		Renders: []Render{
			{ShotName: "SH010", Version: "v1", StartFrame: 1, EndFrame: 10, SourceMedia: source, File: render},
		},
	}

	initial, err := Analyze(manifest, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !initial.OK || len(initial.Actions) != 1 {
		t.Fatalf("unexpected initial report: %+v", initial)
	}
	target := initial.Actions[0].Destination
	writeTestFile(t, target, "existing render")

	report, err := Analyze(manifest, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.OK {
		t.Fatal("different existing destination must block")
	}
	if len(report.Conflicts) != 1 || report.Conflicts[0].Kind != "destination_exists" {
		t.Fatalf("unexpected conflicts: %+v", report.Conflicts)
	}
	if _, err := Apply(context.Background(), report); !errors.Is(err, ErrBatchNotUnique) {
		t.Fatalf("Apply error = %v, want ErrBatchNotUnique", err)
	}
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != "existing render" {
		t.Fatalf("existing destination was overwritten: %q", content)
	}
}

func TestAnalyzeRejectsDeclaredSourceHashMismatch(t *testing.T) {
	root := t.TempDir()
	source := writeTestFile(t, filepath.Join(root, "source.mov"), "actual source")
	render := writeTestFile(t, filepath.Join(root, "render.exr"), "render")

	report, err := Analyze(Manifest{
		Destination: filepath.Join(root, "published"),
		Renders: []Render{{
			ShotName:     "SH010",
			Version:      "v1",
			StartFrame:   1,
			EndFrame:     10,
			SourceMedia:  source,
			SourceSHA256: testHash("f"),
			File:         render,
		}},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.OK || report.Summary.Invalid != 1 {
		t.Fatalf("hash mismatch should be invalid: %+v", report)
	}
	if !strings.Contains(report.Unmatched[0].Reason, "does not match") {
		t.Fatalf("unexpected reason: %s", report.Unmatched[0].Reason)
	}
}

func TestApplyStopsWhenSourceMediaChangesAfterAnalysis(t *testing.T) {
	root := t.TempDir()
	source := writeTestFile(t, filepath.Join(root, "source.mov"), "source before")
	render := writeTestFile(t, filepath.Join(root, "render.exr"), "render")

	report, err := Analyze(Manifest{
		Destination: filepath.Join(root, "published"),
		Renders: []Render{{
			ShotName:    "SH010",
			Version:     "v1",
			StartFrame:  1,
			EndFrame:    10,
			SourceMedia: source,
			File:        render,
		}},
	}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !report.OK {
		t.Fatalf("expected valid report: %+v", report.Unmatched)
	}
	writeTestFile(t, source, "source changed")

	if _, err := Apply(context.Background(), report); err == nil {
		t.Fatal("expected source identity re-verification to fail")
	}
	if _, err := os.Stat(report.Actions[0].Destination); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("destination should not exist after abort: %v", err)
	}
}
