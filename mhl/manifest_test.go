package mhl

import (
	"strings"
	"testing"
)

func TestParseManifestV2(t *testing.T) {
	const document = `<?xml version="1.0"?>
<hashlist version="2.0" xmlns="urn:ASC:MHL:v2.0">
  <hashes>
    <hash>
      <path size="5">Clips\A.mov</path>
      <sha256>ABCDEF</sha256>
      <md5>012345</md5>
    </hash>
    <hash>
      <path size="4">clips/a.mov</path>
      <hash algorithm="SHA-256" action="original">FEDCBA</hash>
    </hash>
  </hashes>
  <references>
    <hashlistreference><path>child/ascmhl/0001_child.mhl</path></hashlistreference>
  </references>
</hashlist>`

	manifest, err := ParseManifest(strings.NewReader(document), "card.mhl")
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if manifest.Root != "hashlist" || manifest.Version != "2.0" {
		t.Fatalf("unexpected root/version: %#v", manifest)
	}
	if len(manifest.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(manifest.Entries))
	}
	if got := manifest.Entries[0].RelativePath; got != "Clips/A.mov" {
		t.Fatalf("relative path = %q", got)
	}
	if got := *manifest.Entries[0].Size; got != 5 {
		t.Fatalf("size = %d, want 5", got)
	}
	if got := manifest.Entries[0].Hashes[0]; got.Algorithm != "sha256" || got.Value != "abcdef" {
		t.Fatalf("sha256 hash = %#v", got)
	}
	if got := manifest.Entries[1].Hashes[0]; got.Algorithm != "sha256" ||
		got.Value != "fedcba" || got.Action != "original" {
		t.Fatalf("generic hash = %#v", got)
	}
	if len(manifest.References) != 1 || manifest.References[0] != "child/ascmhl/0001_child.mhl" {
		t.Fatalf("references = %#v", manifest.References)
	}
}

func TestParseManifestV1(t *testing.T) {
	const document = `<?xml version="1.0"?>
<hashlist version="1.1">
  <creatorinfo><username>u</username></creatorinfo>
  <hash>
    <file>Reel\A001.mov</file>
    <size>12</size>
    <md5>00112233445566778899aabbccddeeff</md5>
    <sha1>00112233445566778899aabbccddeeff00112233</sha1>
    <hashdate>2020-01-01T00:00:00Z</hashdate>
  </hash>
</hashlist>`

	manifest, err := ParseManifest(strings.NewReader(document), "legacy.mhl")
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if len(manifest.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(manifest.Entries))
	}
	entry := manifest.Entries[0]
	if entry.RelativePath != "Reel/A001.mov" || entry.Size == nil || *entry.Size != 12 {
		t.Fatalf("entry = %#v", entry)
	}
	if len(entry.Hashes) != 2 {
		t.Fatalf("hashes = %#v", entry.Hashes)
	}
}

func TestParseManifestRejectsEscapingPath(t *testing.T) {
	const document = `<hashlist><hash><path>../outside.mov</path></hash></hashlist>`
	_, err := ParseManifest(strings.NewReader(document), "bad.mhl")
	if err == nil || !strings.Contains(err.Error(), "escapes") {
		t.Fatalf("expected escape error, got %v", err)
	}
}
