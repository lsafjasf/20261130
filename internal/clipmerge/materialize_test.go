package clipmerge

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func bytesHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestVerifyAndMaterialize(t *testing.T) {
	dir := t.TempDir()
	a := bytes.Repeat([]byte{'a'}, 10000)
	copy(a[8000:], bytes.Repeat([]byte{'x'}, 2000))
	b := bytes.Repeat([]byte{'b'}, 12000)
	copy(b[:2000], bytes.Repeat([]byte{'x'}, 2000))
	if err := os.WriteFile(filepath.Join(dir, "A.mxf"), a, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "B.mxf"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A", Sequence: 1, Path: "A.mxf", Size: int64(len(a)),
				StartTimecode: "10:00:00:00", DurationFrames: 1800,
				Head: probe("10:00:00:00", 0, 1000, 30, bytesHash(a[:1000])),
				Tail: probe("10:00:58:00", 8000, 2000, 60, bytesHash(a[8000:])),
			},
			{
				ID: "B", Sequence: 2, Path: "B.mxf", Size: int64(len(b)),
				StartTimecode: "10:00:58:00", DurationFrames: 1800,
				Head: probe("10:00:58:00", 0, 2000, 60, bytesHash(b[:2000])),
				Tail: probe("10:01:56:00", 10000, 2000, 60, bytesHash(b[10000:])),
			},
		},
	}
	if err := VerifySources(m, dir); err != nil {
		t.Fatal(err)
	}
	report, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "continuous.bin")
	hash, err := Materialize(report, dir, dest, false)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	want := append(append([]byte(nil), a...), b[2000:]...)
	if !bytes.Equal(got, want) {
		t.Fatalf("materialized bytes differ: got %d, want %d", len(got), len(want))
	}
	if hash != bytesHash(want) {
		t.Fatalf("output hash = %s, want %s", hash, bytesHash(want))
	}
}

func TestVerifyRejectsProbeMismatch(t *testing.T) {
	dir := t.TempDir()
	data := bytes.Repeat([]byte{'a'}, 100)
	if err := os.WriteFile(filepath.Join(dir, "A.mxf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{{
			ID: "A", Sequence: 1, Path: "A.mxf", Size: 100,
			StartTimecode: "10:00:00:00", DurationFrames: 30,
			Head: probe("10:00:00:00", 0, 100, 30, testHash("not-the-file")),
		}},
	}
	if err := VerifySources(m, dir); err == nil {
		t.Fatal("expected SHA-256 mismatch")
	}
}
