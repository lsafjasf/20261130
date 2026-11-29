package mhl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type testManifestEntry struct {
	path string
	size int
	sha  string
}

func writeTestFile(t *testing.T, root, relative, contents string) {
	t.Helper()
	filename := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filename, []byte(contents), 0o644); err != nil {
		t.Fatalf("write %s: %v", relative, err)
	}
}

func writeTestManifest(t *testing.T, filename string, entries []testManifestEntry) {
	t.Helper()
	var b strings.Builder
	b.WriteString(`<?xml version="1.0"?>` + "\n")
	b.WriteString(`<hashlist version="2.0" xmlns="urn:ASC:MHL:v2.0"><hashes>` + "\n")
	for _, entry := range entries {
		fmt.Fprintf(&b, "<hash><path size=%q>%s</path><sha256>%s</sha256></hash>\n",
			fmt.Sprint(entry.size), entry.path, entry.sha)
	}
	b.WriteString(`</hashes></hashlist>` + "\n")
	if err := os.MkdirAll(filepath.Dir(filename), 0o755); err != nil {
		t.Fatalf("mkdir manifest: %v", err)
	}
	if err := os.WriteFile(filename, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
}

func testSHA256(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func TestVerifyFindsDifferencesAndIsIdempotent(t *testing.T) {
	base := t.TempDir()
	card := filepath.Join(base, "card")
	copyRoot := filepath.Join(base, "copy")
	manifestPath := filepath.Join(card, "card.mhl")

	writeTestFile(t, card, "Clips/A.mov", "alpha")
	writeTestFile(t, card, "clips/a.mov", "beta")
	writeTestFile(t, copyRoot, "Clips/A.mov", "alpha")
	writeTestFile(t, copyRoot, "clips/a.mov", "beta")
	writeTestFile(t, copyRoot, "Changed.txt", "modified")
	writeTestFile(t, copyRoot, "z-extra.bin", "extra")

	writeTestManifest(t, manifestPath, []testManifestEntry{
		{path: "Clips/A.mov", size: 5, sha: testSHA256("alpha")},
		{path: "clips/a.mov", size: 4, sha: testSHA256("beta")},
		{path: "Changed.txt", size: 8, sha: testSHA256("expected")},
		{path: "Missing.mov", size: 6, sha: testSHA256("absent")},
		{path: "Clips/A.mov", size: 5, sha: testSHA256("alpha")},
	})

	first, err := Verify(context.Background(), manifestPath, copyRoot)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if first.OK || first.Status != "failed" {
		t.Fatalf("unexpected status: %#v", first)
	}
	if first.Summary.Verified != 2 || first.Summary.Missing != 1 ||
		first.Summary.Extra != 1 || first.Summary.Changed != 1 ||
		first.Summary.CaseCollisions != 1 {
		t.Fatalf("summary = %#v", first.Summary)
	}
	if first.Manifest.RawEntries != 5 || first.Manifest.UniquePaths != 4 ||
		first.Manifest.UniqueLinks != 4 || first.Manifest.DuplicateLinks != 1 {
		t.Fatalf("manifest summary = %#v", first.Manifest)
	}
	if len(first.Missing) != 1 || first.Missing[0].RelativePath != "Missing.mov" {
		t.Fatalf("missing = %#v", first.Missing)
	}
	if len(first.Extra) != 1 || first.Extra[0].RelativePath != "z-extra.bin" {
		t.Fatalf("extra = %#v", first.Extra)
	}
	if len(first.Changed) != 1 || !strings.Contains(strings.Join(first.Changed[0].Reasons, " "), "sha256") {
		t.Fatalf("changed = %#v", first.Changed)
	}
	if len(first.CaseCollisions) != 1 ||
		strings.Join(first.CaseCollisions[0].Paths, ",") != "Clips/A.mov,clips/a.mov" {
		t.Fatalf("collisions = %#v", first.CaseCollisions)
	}

	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Verify(context.Background(), manifestPath, copyRoot)
	if err != nil {
		t.Fatalf("second Verify: %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if string(firstJSON) != string(secondJSON) {
		t.Fatalf("verification is not deterministic\nfirst:  %s\nsecond: %s", firstJSON, secondJSON)
	}
}

func TestVerifyDoesNotFoldCaseWhenMatching(t *testing.T) {
	base := t.TempDir()
	manifestPath := filepath.Join(base, "card.mhl")
	copyRoot := filepath.Join(base, "copy")
	writeTestFile(t, copyRoot, "clip/A.mov", "alpha")
	writeTestManifest(t, manifestPath, []testManifestEntry{
		{path: "Clip/A.mov", size: 5, sha: testSHA256("alpha")},
	})

	report, err := Verify(context.Background(), manifestPath, copyRoot)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if report.Summary.Verified != 0 || report.Summary.Missing != 1 || report.Summary.Extra != 1 {
		t.Fatalf("summary = %#v", report.Summary)
	}
	if len(report.Missing) != 1 || len(report.Missing[0].CaseAliases) != 1 ||
		report.Missing[0].CaseAliases[0] != "clip/A.mov" {
		t.Fatalf("missing aliases = %#v", report.Missing)
	}
	if len(report.Extra) != 1 || len(report.Extra[0].CaseAliases) != 1 ||
		report.Extra[0].CaseAliases[0] != "Clip/A.mov" {
		t.Fatalf("extra aliases = %#v", report.Extra)
	}
	if len(report.CaseCollisions) != 1 {
		t.Fatalf("collisions = %#v", report.CaseCollisions)
	}
}

func TestVerifyRebasesReferencedManifestPaths(t *testing.T) {
	base := t.TempDir()
	historyRoot := filepath.Join(base, "card", "root")
	rootManifest := filepath.Join(historyRoot, "ascmhl", "0001_root.mhl")
	childManifest := filepath.Join(historyRoot, "child", "ascmhl", "0001_child.mhl")
	copyRoot := filepath.Join(base, "copy")

	writeTestFile(t, copyRoot, "root.txt", "root")
	writeTestFile(t, copyRoot, "child/child.txt", "child")

	rootDocument := fmt.Sprintf(`<hashlist version="2.0"><hashes>
<hash><path size="4">root.txt</path><sha256>%s</sha256></hash>
</hashes><references><hashlistreference>
<path>child/ascmhl/0001_child.mhl</path>
</hashlistreference></references></hashlist>`, testSHA256("root"))
	if err := os.MkdirAll(filepath.Dir(rootManifest), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rootManifest, []byte(rootDocument), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestManifest(t, childManifest, []testManifestEntry{
		{path: "child.txt", size: 5, sha: testSHA256("child")},
	})

	report, err := Verify(context.Background(), rootManifest, copyRoot)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if !report.OK || report.Summary.Verified != 2 {
		t.Fatalf("report = %#v", report)
	}
	if len(report.Manifest.Files) != 2 {
		t.Fatalf("manifest files = %#v", report.Manifest.Files)
	}
}

func TestVerifyReportsMissingReferenceAsFailure(t *testing.T) {
	base := t.TempDir()
	manifestPath := filepath.Join(base, "card", "ascmhl", "0001_card.mhl")
	copyRoot := filepath.Join(base, "copy")
	document := `<hashlist version="2.0"><references><hashlistreference>
<path>missing/ascmhl/0001.mhl</path>
</hashlistreference></references></hashlist>`
	if err := os.MkdirAll(filepath.Dir(manifestPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(copyRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(manifestPath, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Verify(context.Background(), manifestPath, copyRoot)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if report.OK || report.Summary.Warnings != 1 || len(report.Warnings) != 1 {
		t.Fatalf("report = %#v", report)
	}
}

func TestVerifyUsesLatestGenerationForSamePath(t *testing.T) {
	base := t.TempDir()
	historyRoot := filepath.Join(base, "card")
	copyRoot := filepath.Join(base, "copy")
	firstManifest := filepath.Join(historyRoot, "ascmhl", "0001_card.mhl")
	secondManifest := filepath.Join(historyRoot, "ascmhl", "0002_card.mhl")

	writeTestFile(t, copyRoot, "clip.mov", "old")
	writeTestManifest(t, firstManifest, []testManifestEntry{
		{path: "clip.mov", size: 3, sha: testSHA256("old")},
	})
	writeTestManifest(t, secondManifest, []testManifestEntry{
		{path: "clip.mov", size: 3, sha: testSHA256("new")},
	})

	report, err := Verify(context.Background(), filepath.Dir(firstManifest), copyRoot)
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	if report.Summary.Changed != 1 || report.Summary.Verified != 0 {
		t.Fatalf("summary = %#v", report.Summary)
	}
	if len(report.Manifest.Files) != 2 || len(report.Chain) != 2 {
		t.Fatalf("history was not retained: %#v", report)
	}
}
