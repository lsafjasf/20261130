package migrate

import (
	"os"
	"path/filepath"
	"testing"

	"clipid/internal/media"
)

func TestApplyCopiesAndDeduplicates(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "20261128")

	mkClip := func(name, body string) string {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	first := mkClip("C0001.MP4", "day-one-content")
	second := mkClip("C0002.MP4", "day-two-content")
	mkClip("C0003.MP4", "day-one-content")

	dest := filepath.Join(root, "migrated")
	tree, err := media.Scan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	records, err := media.Build(tree, media.Options{Roots: []string{root}, Destination: dest})
	if err != nil {
		t.Fatal(err)
	}

	journal := filepath.Join(root, "journal.jsonl")
	res, err := Apply(records, journal)
	if err != nil {
		t.Fatal(err)
	}
	if res.Copied != 2 || res.Skipped != 1 || res.Blocked != 0 {
		t.Fatalf("result = %+v", res)
	}

	var copiedTargets []string
	for _, e := range res.Entries {
		if e.Action == "copy" {
			if _, err := os.Stat(e.To); err != nil {
				t.Fatalf("copied target missing: %v", err)
			}
			copiedTargets = append(copiedTargets, e.To)
		}
	}
	if len(copiedTargets) != 2 {
		t.Fatalf("copied targets = %v", copiedTargets)
	}

	// Second run must not overwrite or duplicate anything.
	res2, err := Apply(records, journal)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Copied != 0 || res2.Blocked != 2 {
		t.Fatalf("rerun result = %+v", res2)
	}

	if _, err := os.Stat(first); err != nil {
		t.Fatal("source must remain untouched")
	}
	if _, err := os.Stat(second); err != nil || os.IsNotExist(err) {
		t.Fatal("sources must remain untouched")
	}
	if info, err := os.Stat(journal); err != nil || info.Size() == 0 {
		t.Fatalf("journal missing or empty: %v", err)
	}
}

func TestApplyNeverOverwritesExistingTarget(t *testing.T) {
	root := t.TempDir()
	src := filepath.Join(root, "20261128", "C0001.MP4")
	if err := os.MkdirAll(filepath.Dir(src), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("fresh"), 0o644); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(root, "migrated")
	tree, _ := media.Scan([]string{root})
	records, err := media.Build(tree, media.Options{Roots: []string{root}, Destination: dest})
	if err != nil {
		t.Fatal(err)
	}
	target := records[0].TargetPath
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("pre-existing"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Apply(records, filepath.Join(root, "j.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if res.Blocked != 1 {
		t.Fatalf("expected block, got %+v", res)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "pre-existing" {
		t.Fatalf("target was overwritten: %q", got)
	}
}
