package media

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func box(typ string, payload []byte) []byte {
	out := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(out[0:4], uint32(8+len(payload)))
	copy(out[4:8], typ)
	copy(out[8:], payload)
	return out
}

func v0Mvhd(createdMac uint32, timescale uint32, duration uint32) []byte {
	p := make([]byte, 100)
	p[0] = 0 // version 0
	binary.BigEndian.PutUint32(p[4:8], createdMac)
	binary.BigEndian.PutUint32(p[8:12], createdMac+60)
	binary.BigEndian.PutUint32(p[12:16], timescale)
	binary.BigEndian.PutUint32(p[16:20], duration)
	return p
}

// writeMinimalMP4 creates a structurally valid MP4 with ftyp/mvhd/udta.
func writeMinimalMP4(t *testing.T, path, udtaText string, created time.Time) {
	t.Helper()
	createdMac := uint32(created.Unix() + 2082844800)
	var data []byte
	data = append(data, box("ftyp", []byte("mp42"+"\x00\x00\x00\x00"+"mp42isom"))...)
	data = append(data, box("mvhd", v0Mvhd(createdMac, 48000, 48000))...)
	data = append(data, box("udta", []byte(udtaText))...)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeSidecar(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// buildFixture models two shooting days where the camera restarted its
// clip counter at C0001 after a battery swap.
func buildFixture(t *testing.T) (string, []string) {
	t.Helper()
	root := t.TempDir()
	day1 := filepath.Join(root, "2026-11-28")
	day2 := filepath.Join(root, "2026-11-29")
	created1 := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	created2 := time.Date(2026, 11, 29, 8, 30, 0, 0, time.UTC)

	writeMinimalMP4(t, filepath.Join(day1, "C0001.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 09:00:00:00", created1)
	writeMinimalMP4(t, filepath.Join(day2, "C0001.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 08:30:00:00", created2)
	writeMinimalMP4(t, filepath.Join(day2, "C0002.MP4"),
		"SerialNumber A7S3-12AB3456 StartTimecode 08:31:10:00", created2)

	writeSidecar(t, filepath.Join(day1, "C0001.XML"),
		"<clip><CameraId>A7S3-12AB3456</CameraId><Date>2026-11-28</Date><StartTimecode>09:00:00:00</StartTimecode></clip>")
	writeSidecar(t, filepath.Join(day2, "C0001.XML"),
		"<clip><CameraId>A7S3-12AB3456</CameraId><Date>2026-11-29</Date><StartTimecode>08:30:00:00</StartTimecode></clip>")

	clips := []string{
		filepath.Join(day1, "C0001.MP4"),
		filepath.Join(day2, "C0001.MP4"),
		filepath.Join(day2, "C0002.MP4"),
	}
	return root, clips
}

func TestAnalyzeContainer(t *testing.T) {
	root, clips := buildFixture(t)
	info := AnalyzeContainer(clips[0])
	if info.ParseError != "" {
		t.Fatalf("unexpected parse error: %s", info.ParseError)
	}
	if info.Brand != "mp42" {
		t.Fatalf("brand = %q", info.Brand)
	}
	if got := info.Creation.UTC().Format("20060102"); got != "20261128" {
		t.Fatalf("creation date = %s", got)
	}
	if len(info.Serials) == 0 || info.Serials[0].Value != "A7S3-12AB3456" {
		t.Fatalf("serials = %+v", info.Serials)
	}
	if len(info.Timecodes) == 0 || info.Timecodes[0].Value != "09:00:00:00" {
		t.Fatalf("timecodes = %+v", info.Timecodes)
	}
	if !strings.HasPrefix(root, os.TempDir()) {
		t.Fatalf("fixture root sanity: %s", root)
	}
}

func TestBuildDistinguishesResetClipNumbers(t *testing.T) {
	root, _ := buildFixture(t)
	tree, err := Scan([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Clips) != 3 {
		t.Fatalf("clips = %d", len(tree.Clips))
	}
	records, err := Build(tree, Options{Roots: []string{root}, Destination: filepath.Join(root, "migrated")})
	if err != nil {
		t.Fatal(err)
	}

	byRel := map[string]*Record{}
	var resetPair []*Record
	for _, r := range records {
		byRel[r.RelPath] = r
		if strings.HasSuffix(r.RelPath, "C0001.MP4") {
			resetPair = append(resetPair, r)
		}
	}
	if len(resetPair) != 2 {
		t.Fatalf("expected two reset C0001 clips, got %d", len(resetPair))
	}
	if resetPair[0].TargetName == resetPair[1].TargetName {
		t.Fatalf("reset clips collide on target name: %s", resetPair[0].TargetName)
	}
	for _, r := range resetPair {
		if r.Serial.Value != "A7S3-12AB3456" {
			t.Fatalf("serial = %q (%+v)", r.Serial.Value, r.Serial)
		}
		if !strings.HasPrefix(r.TargetName, r.ShootDate.Value+"_") {
			t.Fatalf("target name missing date prefix: %s", r.TargetName)
		}
		if !strings.Contains(r.TargetName, "09000000") && !strings.Contains(r.TargetName, "08300000") {
			t.Fatalf("target name missing compact timecode: %s", r.TargetName)
		}
		assertHasConflict(t, r, KindOriginalNameCollision)
	}
}

func assertHasConflict(t *testing.T, r *Record, kind string) {
	t.Helper()
	for _, c := range r.Conflicts {
		if c.Kind == kind {
			return
		}
	}
	t.Fatalf("record %s missing conflict %s, have %+v", r.RelPath, kind, r.Conflicts)
}

func TestTargetNamesAreDeterministicAndUnique(t *testing.T) {
	root, _ := buildFixture(t)
	tree, _ := Scan([]string{root})
	first, err := Build(tree, Options{Roots: []string{root}, Destination: "migrated"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Build(tree, Options{Roots: []string{root}, Destination: "migrated"})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for i, r := range first {
		if r.TargetName != second[i].TargetName {
			t.Fatalf("non-deterministic naming: %s vs %s", r.TargetName, second[i].TargetName)
		}
		if seen[r.TargetName] {
			t.Fatalf("duplicate target name %s", r.TargetName)
		}
		seen[r.TargetName] = true
		if strings.ContainsAny(r.TargetName, "abcdefghijklmnopqrstuvwxyz") &&
			filepath.Ext(r.TargetName) != ".mp4" {
			t.Fatalf("unexpected lowercase token in %s", r.TargetName)
		}
	}
}

func TestExactDuplicateAndWeakIdentity(t *testing.T) {
	root := t.TempDir()
	created := time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)
	dir := filepath.Join(root, "no-meta")
	writeMinimalMP4(t, filepath.Join(dir, "a.MP4"), "nothing useful here", created)
	if err := os.Link(filepath.Join(dir, "a.MP4"), filepath.Join(dir, "b.MP4")); err != nil {
		t.Fatal(err)
	}
	tree, _ := Scan([]string{root})
	records, err := Build(tree, Options{Roots: []string{root}})
	if err != nil {
		t.Fatal(err)
	}
	if records[0].SHA256 != records[1].SHA256 {
		t.Fatal("hard-linked pair must hash identically")
	}
	assertHasConflict(t, records[1], KindExactDuplicate)
	assertHasConflict(t, records[0], KindWeakIdentity)
}

func TestLengthenIsDeterministic(t *testing.T) {
	chain := []int{8, 12, 16, 24, 32}
	for i := 0; i+1 < len(chain); i++ {
		if got := Lengthen(chain[i]); got != chain[i+1] {
			t.Fatalf("Lengthen(%d) = %d want %d", chain[i], got, chain[i+1])
		}
	}
	if got := Lengthen(32); got != 32 {
		t.Fatalf("Lengthen(32) = %d, full digest is the ceiling", got)
	}
}

func TestShortHashCollisionExtendsPrefix(t *testing.T) {
	recs := []*Record{
		{SHA256: "abcdef0111111111111111111111111111111111111111111111111111111111"},
		{SHA256: "abcdef0122222222222222222222222222222222222222222222222222222222"},
	}
	for _, r := range recs {
		r.Hash8 = ShortHash(r.SHA256, 8)
		r.ShootDate = Field{Value: "20261128"}
		r.Serial = Field{Value: "SN1"}
		r.Timecode = Field{Value: "09000000"}
		r.SourcePath = "/tmp/x.MP4"
	}
	assignTargetNames(recs, Options{Destination: "migrated", ShortHash: 8})
	if recs[0].TargetName == recs[1].TargetName {
		t.Fatalf("distinct digests must not share a slot: %s", recs[0].TargetName)
	}
	if len(recs[0].Hash8) <= 8 {
		t.Fatalf("hash prefix should have been extended: %s", recs[0].Hash8)
	}
	// Re-running yields identical names: no randomness anywhere.
	again := []*Record{
		{SHA256: recs[0].SHA256, ShootDate: recs[0].ShootDate, Serial: recs[0].Serial, Timecode: recs[0].Timecode, SourcePath: "/tmp/x.MP4"},
		{SHA256: recs[1].SHA256, ShootDate: recs[1].ShootDate, Serial: recs[1].Serial, Timecode: recs[1].Timecode, SourcePath: "/tmp/x.MP4"},
	}
	assignTargetNames(again, Options{Destination: "migrated", ShortHash: 8})
	if again[0].TargetName != recs[0].TargetName || again[1].TargetName != recs[1].TargetName {
		t.Fatal("naming is not deterministic across runs")
	}
}

func TestNormalizeDateAndTimecode(t *testing.T) {
	cases := map[string]string{
		"2026-11-29": "20261129",
		"20261128":   "20261128",
		"29.11.2026": "20261129",
		"2026/13/01": "",
		"not-a-date": "",
	}
	for in, want := range cases {
		if got := NormalizeDate(in); got != want {
			t.Fatalf("NormalizeDate(%q) = %q want %q", in, got, want)
		}
	}
	if got := compactTimecode("08:30:00:00"); got != "08300000" {
		t.Fatalf("compactTimecode = %s", got)
	}
	if got := compactTimecode(""); got != "NOTC" {
		t.Fatalf("empty timecode = %s", got)
	}
	if got := sanitizeToken("a7s3-12ab/3456"); got != "A7S3_12AB_3456" {
		t.Fatalf("sanitizeToken = %s", got)
	}
}
