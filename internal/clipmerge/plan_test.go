package clipmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func testHash(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func probe(tc string, offset, bytes, frames int64, hash string) *Probe {
	return &Probe{Timecode: tc, Offset: offset, Bytes: bytes, Frames: frames, SHA256: hash}
}

func TestBuildTrueOverlap(t *testing.T) {
	overlapHash := testHash("overlap")
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A001", Sequence: 1, Path: "card-a/A001.mxf", Size: 10000,
				StartTimecode: "10:00:00:00", DurationFrames: 1800,
				Head: probe("10:00:00:00", 0, 1000, 30, testHash("a-head")),
				Tail: probe("10:00:58:00", 8000, 2000, 60, overlapHash),
			},
			{
				ID: "B001", Sequence: 2, Path: "card-b/B001.mxf", Size: 12000,
				StartTimecode: "10:00:58:00", DurationFrames: 1800,
				Head: probe("10:00:58:00", 0, 2000, 60, overlapHash),
				Tail: probe("10:01:56:00", 10000, 2000, 60, testHash("b-tail")),
			},
		},
	}
	report, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Boundaries) != 1 || report.Boundaries[0].Kind != KindTrueOverlap {
		t.Fatalf("unexpected boundaries: %+v", report.Boundaries)
	}
	b := report.Boundaries[0]
	if b.OverlapFrames != 60 || b.TrimmedBytes != 2000 || !b.VerifiedSHA256 {
		t.Fatalf("unexpected overlap decision: %+v", b)
	}
	if got := report.NewClips[0].Ranges[0]; got.Offset != 0 || got.Bytes != 10000 {
		t.Fatalf("clip A range = %+v", got)
	}
	if got := report.NewClips[1].Ranges[0]; got.Offset != 2000 || got.Bytes != 10000 {
		t.Fatalf("clip B range = %+v", got)
	}
	if report.NewClips[1].StartTimecode != "10:01:00:00" || report.NewClips[1].Frames != 1740 {
		t.Fatalf("unexpected clip B: %+v", report.NewClips[1])
	}
	if !report.Asset.Contiguous || report.Asset.Frames != 3540 || report.Asset.Bytes != 20000 {
		t.Fatalf("unexpected asset: %+v", report.Asset)
	}
	if report.Asset.StartTimecode != "10:00:00:00" ||
		report.Asset.EndTimecodeExclusive != "10:01:58:00" {
		t.Fatalf("unexpected asset timecodes: %+v", report.Asset)
	}
}

func TestBuildCameraDuplicateFrame(t *testing.T) {
	dup := testHash("duplicate-frame")
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A", Sequence: 1, Path: "A.mxf", Size: 10000,
				StartTimecode: "10:00:00:00", DurationFrames: 1800,
				Head: probe("10:00:00:00", 0, 100, 1, testHash("a-head")),
				Tail: probe("10:00:59:29", 9900, 100, 1, dup),
			},
			{
				ID: "B", Sequence: 2, Path: "B.mxf", Size: 12000,
				StartTimecode: "10:01:00:00", DurationFrames: 1800,
				Head: probe("10:01:00:00", 0, 100, 1, dup),
				Tail: probe("10:01:59:29", 11900, 100, 1, testHash("b-tail")),
			},
		},
	}
	report, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	b := report.Boundaries[0]
	if b.Kind != KindCameraDuplicateFrame || b.OverlapFrames != 0 ||
		b.TrimmedFrames != 1 || b.TrimmedBytes != 100 {
		t.Fatalf("unexpected duplicate decision: %+v", b)
	}
	if report.NewClips[1].Ranges[0].Offset != 100 || report.NewClips[1].Frames != 1799 {
		t.Fatalf("unexpected duplicate trim: %+v", report.NewClips[1])
	}
	if report.Asset.Contiguous {
		t.Fatal("dropping an adjacent duplicate frame should expose a one-frame timeline gap")
	}
}

func TestBuildPowerLossTruncation(t *testing.T) {
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A", Sequence: 1, Path: "A.mxf", Size: 10000,
				StartTimecode: "10:00:00:00", DurationFrames: 1800, ValidFrames: 1799,
				GoodBytes: 9000, EndState: "power_loss",
				Head: probe("10:00:00:00", 0, 100, 1, testHash("a-head")),
				Tail: probe("10:00:59:29", 8900, 100, 1, testHash("a-tail")),
			},
			{
				ID: "B", Sequence: 2, Path: "B.mxf", Size: 12000,
				StartTimecode: "10:01:00:00", DurationFrames: 1800,
				Head: probe("10:01:00:00", 0, 100, 1, testHash("b-head")),
				Tail: probe("10:01:59:29", 11900, 100, 1, testHash("b-tail")),
			},
		},
	}
	report, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	b := report.Boundaries[0]
	if b.Kind != KindPowerLossTruncation || !b.PowerLoss ||
		b.GapFrames != 1 || b.ExcludedTailBytes != 1000 || b.MissingFrames != 1 {
		t.Fatalf("unexpected truncation decision: %+v", b)
	}
	if report.NewClips[0].Ranges[0].Bytes != 9000 || report.NewClips[1].Ranges[0].Offset != 0 {
		t.Fatalf("unexpected truncated ranges: %+v", report.NewClips)
	}
}

func TestBuildRejectsUnverifiedTimecodeOverlap(t *testing.T) {
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A", Sequence: 1, Path: "A.mxf", Size: 1000,
				StartTimecode: "10:00:00:00", DurationFrames: 300,
				Tail: probe("10:00:08:00", 800, 200, 60, testHash("a-tail")),
			},
			{
				ID: "B", Sequence: 2, Path: "B.mxf", Size: 1000,
				StartTimecode: "10:00:08:00", DurationFrames: 300,
				Head: probe("10:00:08:00", 0, 200, 60, testHash("b-head")),
			},
		},
	}
	if _, err := Build(m); err == nil {
		t.Fatal("expected hash mismatch error")
	}
}

func TestBuildUnwrapsMidnight(t *testing.T) {
	m := &Manifest{
		FrameRate: "30/1",
		Clips: []Clip{
			{
				ID: "A", Sequence: 1, Path: "A.mxf", Size: 1000,
				StartTimecode: "23:59:59:00", DurationFrames: 30,
				Head: probe("23:59:59:00", 0, 100, 1, testHash("a-head")),
				Tail: probe("23:59:59:29", 900, 100, 1, testHash("a-tail")),
			},
			{
				ID: "B", Sequence: 2, Path: "B.mxf", Size: 2000,
				StartTimecode: "00:00:00:00", DurationFrames: 900,
				Head: probe("00:00:00:00", 0, 100, 1, testHash("b-head")),
				Tail: probe("00:00:29:29", 1900, 100, 1, testHash("b-tail")),
			},
		},
	}
	report, err := Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if report.Boundaries[0].Kind != KindCleanJoin || report.Boundaries[0].GapFrames != 0 {
		t.Fatalf("unexpected midnight boundary: %+v", report.Boundaries[0])
	}
	if !report.Asset.Contiguous || report.Asset.Frames != 930 {
		t.Fatalf("unexpected midnight asset: %+v", report.Asset)
	}
	if report.Asset.EndTimecodeExclusive != "00:00:30:00" {
		t.Fatalf("unexpected midnight end: %s", report.Asset.EndTimecodeExclusive)
	}
}
