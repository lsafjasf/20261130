package clipmerge

import "testing"

func TestParseFrameRate(t *testing.T) {
	tb, err := ParseFrameRate("30000/1001")
	if err != nil {
		t.Fatal(err)
	}
	if tb.Num != 30000 || tb.Den != 1001 || tb.Nominal != 30 {
		t.Fatalf("unexpected timebase: %+v", tb)
	}
	if _, err := ParseFrameRate("30000"); err == nil {
		t.Fatal("expected malformed rate error")
	}
}

func TestTimecodeRoundTrip(t *testing.T) {
	ndf, err := ParseFrameRate("25/1")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"00:00:00:00", "01:02:03:04", "23:59:59:24"} {
		tc, err := ParseTimecode(s, ndf)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if got := FormatTimecode(tc.Frames, ndf, false); got != s {
			t.Fatalf("%s round trip = %s", s, got)
		}
	}

	df, err := ParseFrameRate("30000/1001")
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]int64{
		"00:00:00;00": 0,
		"00:00:59;29": 1799,
		"00:01:00;02": 1800,
		"00:10:00;00": 17982,
	}
	for s, want := range cases {
		tc, err := ParseTimecode(s, df)
		if err != nil {
			t.Fatalf("%s: %v", s, err)
		}
		if tc.Frames != want {
			t.Fatalf("%s = %d, want %d", s, tc.Frames, want)
		}
		if got := FormatTimecode(tc.Frames, df, true); got != s {
			t.Fatalf("%s round trip = %s", s, got)
		}
	}
	if _, err := ParseTimecode("00:01:00;00", df); err == nil {
		t.Fatal("expected invalid dropped-frame label error")
	}
}

func TestTimecodeWrap(t *testing.T) {
	tb, err := ParseFrameRate("30/1")
	if err != nil {
		t.Fatal(err)
	}
	day := tb.framesPerDay(false)
	if got := alignFrame(0, day-1, day); got != day {
		t.Fatalf("alignFrame wrapped to %d, want %d", got, day)
	}
}
