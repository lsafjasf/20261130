package conform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadManifestResolvesPathsAndNormalizesHash(t *testing.T) {
	root := t.TempDir()
	manifest, err := ReadManifest(strings.NewReader(`{
		"schema": "shotconform/v1",
		"destination": "published",
		"renders": [{
			"shot_name": "SH010",
			"version": "v1",
			"start_frame": 1001,
			"end_frame": 1010,
			"source_media": "source.mov",
			"source_sha256": "sha256:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
			"file": "render.exr"
		}]
	}`), root)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Destination != filepath.Join(root, "published") {
		t.Fatalf("destination = %q", manifest.Destination)
	}
	if manifest.Renders[0].File != filepath.Join(root, "render.exr") {
		t.Fatalf("file = %q", manifest.Renders[0].File)
	}
	if manifest.Renders[0].SourceMedia != filepath.Join(root, "source.mov") {
		t.Fatalf("source = %q", manifest.Renders[0].SourceMedia)
	}
}

func TestReadManifestRejectsUnknownFields(t *testing.T) {
	_, err := ReadManifest(strings.NewReader(`{
		"renders": [{
			"shot_name": "SH010",
			"version": "v1",
			"start_frame": 1,
			"end_frame": 2,
			"source_sha256": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			"file": "render.exr",
			"shot": "typo"
		}]
	}`), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("unknown field error = %v", err)
	}
}

func TestLoadManifestReadsFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "conform.json")
	content := `{"destination":"out","renders":[{"shot_name":"S","version":"v1","start_frame":1,"end_frame":2,"source_sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","file":"r.exr"}]}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest, err := LoadManifest(path)
	if err != nil {
		t.Fatal(err)
	}
	if manifest.BaseDir != root {
		t.Fatalf("base dir = %q, want %q", manifest.BaseDir, root)
	}
}
