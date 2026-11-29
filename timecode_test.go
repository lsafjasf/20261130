package reanchor

import "testing"

func TestTimecodeRoundTrip(t *testing.T) {
	cases := []struct {
		tc   string
		fps  int
		want Frame
	}{
		{"00:00:00:00", 25, 0},
		{"00:00:01:00", 25, 25},
		{"00:01:00:00", 25, 1500},
		{"01:00:00:00", 25, 90000},
		{"00:00:01:12", 24, 36},
	}
	for _, tc := range cases {
		got, err := ParseTimecode(tc.tc, tc.fps)
		if err != nil {
			t.Fatalf("parse %s: %v", tc.tc, err)
		}
		if got != tc.want {
			t.Fatalf("parse %s = %d, want %d", tc.tc, got, tc.want)
		}
		if back := FormatTimecode(got, tc.fps); back != tc.tc {
			t.Fatalf("format %d = %q, want %q", got, back, tc.tc)
		}
	}
}

func TestParseBareFrameAndRejectBadTimecode(t *testing.T) {
	got, err := ParseTimecode("1250", 25)
	if err != nil || got != 1250 {
		t.Fatalf("bare frame parse = %d, %v", got, err)
	}
	if _, err := ParseTimecode("00:00:00:25", 25); err == nil {
		t.Fatal("expected out-of-range frame error")
	}
	if _, err := ParseTimecode("1:2:3", 25); err == nil {
		t.Fatal("expected malformed timecode error")
	}
}

func TestHammingAndCompare(t *testing.T) {
	a := uint64(0b1010)
	b := uint64(0b1001)
	if d := HammingDistance(a, b); d != 2 {
		t.Fatalf("hamming = %d, want 2", d)
	}
	if got := CompareHash(EncodeHash(a), EncodeHash(a), 0); got != ContentExact {
		t.Fatalf("exact compare = %v", got)
	}
	if got := CompareHash(EncodeHash(a), EncodeHash(b), 2); got != ContentPerceptual {
		t.Fatalf("perceptual compare = %v", got)
	}
	if got := CompareHash(EncodeHash(a), EncodeHash(b), 1); got != ContentMismatch {
		t.Fatalf("mismatch compare = %v", got)
	}
	if got := CompareHash("", EncodeHash(b), 2); got != ContentAbsent {
		t.Fatalf("absent compare = %v", got)
	}
}
