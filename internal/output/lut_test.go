package output

import (
	"bytes"
	"math"
	"strconv"
	"strings"
	"testing"

	"shadetrack/internal/model"
)

func TestKneeMonotonic(t *testing.T) {
	prev := -1.0
	for i := 0; i <= 100; i++ {
		v := float64(i) / 100 * 1.4
		got := knee(v, 0.85, 0.25)
		if got < prev-1e-12 {
			t.Fatalf("knee not monotonic at %.3f: %.4f < %.4f", v, got, prev)
		}
		prev = got
	}
}

func TestKneeSaturatesBelowOne(t *testing.T) {
	high := knee(10, 0.85, 0.25)
	if high > 1 {
		t.Fatalf("knee must never exceed 1, got %.6f", high)
	}
	if math.Abs(high-1) > 0.02 {
		t.Fatalf("knee should approach 1 far into the knee, got %.6f", high)
	}
}

func TestWriteCube(t *testing.T) {
	c := model.Correction{Camera: "cam0", Time: 100, MultR: 1.1, MultG: 1, MultB: 0.95, KneeStart: 0.85}
	var buf bytes.Buffer
	if err := WriteCube(&buf, c, 33); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "LUT_1D_SIZE 33") {
		t.Fatal("missing LUT size header")
	}
	lines := strings.Split(strings.TrimSpace(text), "\n")
	last := strings.Fields(lines[len(lines)-1])
	if len(last) != 3 {
		t.Fatalf("top LUT entry should have 3 channels: %v", last)
	}
	for _, f := range last {
		v, err := strconv.ParseFloat(f, 64)
		if err != nil || v < 0 || v > 1 {
			t.Fatalf("LUT entries must stay within [0,1]: %v", last)
		}
	}
}
