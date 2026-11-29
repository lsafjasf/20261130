package adr

import (
	"encoding/json"
	"testing"
)

func TestParseRate(t *testing.T) {
	cases := map[string]Rate{
		"24":         {24, 1},
		"23.976":     {24000, 1001},
		"29.97":      {30000, 1001},
		"59.94":      {60000, 1001},
		"24000/1001": {24000, 1001},
		"24.0":       {24, 1},
		"50/2":       {25, 1},
		"25":         {25, 1},
	}
	for input, want := range cases {
		got, err := ParseRate(input)
		if err != nil {
			t.Fatalf("ParseRate(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("ParseRate(%q) = %+v, want %+v", input, got, want)
		}
	}
}

func TestParseMarkNDF(t *testing.T) {
	rate, _ := ParseRate("24")
	cases := map[string]int64{
		"1000":         1000,
		"1000f":        1000,
		"00:00:42:02":  1010,
		"00:00:01.500": 36,
	}
	for input, want := range cases {
		got, err := ParseMark(Mark(input), rate)
		if err != nil {
			t.Fatalf("ParseMark(%q): %v", input, err)
		}
		if got != want {
			t.Errorf("ParseMark(%q) = %d, want %d", input, got, want)
		}
	}
	if got := FormatFrame(1010, rate, false); got != "00:00:42:02" {
		t.Errorf("FormatFrame(1010) = %q", got)
	}
}

func TestDropFrameRoundTrip(t *testing.T) {
	rate, _ := ParseRate("29.97")
	cases := map[string]int64{
		"00:00:00;00": 0,
		"00:01:00;02": 1800,
		"00:10:00;00": 17982,
	}
	for tc, wantFrame := range cases {
		got, err := ParseMark(Mark(tc), rate)
		if err != nil {
			t.Fatalf("ParseMark(%q): %v", tc, err)
		}
		if got != wantFrame {
			t.Errorf("ParseMark(%q) = %d, want %d", tc, got, wantFrame)
		}
		if back := FormatFrame(wantFrame, rate, true); back != tc {
			t.Errorf("FormatFrame(%d) = %q, want %q", wantFrame, back, tc)
		}
	}
	if _, err := ParseMark("00:01:00;00", rate); err == nil {
		t.Error("expected invalid dropped label 00:01:00;00")
	}
}

func TestInvalidMarks(t *testing.T) {
	rate, _ := ParseRate("24")
	for _, input := range []string{"", "abc", "00:00:60:00", "00:00:01:24"} {
		if _, err := ParseMark(Mark(input), rate); err == nil {
			t.Errorf("ParseMark(%q) should fail", input)
		}
	}
}

func TestNumericFPSInput(t *testing.T) {
	var project Project
	if err := json.Unmarshal([]byte(`{"fps": 24}`), &project); err != nil {
		t.Fatal(err)
	}
	if project.FPS != FrameRate("24") {
		t.Errorf("fps = %q, want 24", project.FPS)
	}
}
