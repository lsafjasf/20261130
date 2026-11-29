package main

import (
	"math"
	"testing"
)

func TestSolveRampHitsAdvanceExactly(t *testing.T) {
	cases := []struct{ advance, dur, r0 float64 }{
		{advance: 25, dur: 10, r0: 0.25},
		{advance: 12.3, dur: 8, r0: 0.5},
		{advance: 40, dur: 14.5, r0: 0.1},
	}
	for _, c := range cases {
		p, err := SolveRamp(c.advance, c.dur, c.r0, 1.0, 1.0, 4.0)
		if err != nil {
			t.Fatalf("SolveRamp(%v): %v", c, err)
		}
		if got := p.Advance(p.Dur); math.Abs(got-c.advance) > 1e-9 {
			t.Errorf("advance = %.12f, want %.12f", got, c.advance)
		}
		if math.Abs(p.RateAt(0)-c.r0) > 1e-12 {
			t.Errorf("start rate = %v, want %v", p.RateAt(0), c.r0)
		}
		if math.Abs(p.RateAt(p.Dur)-1.0) > 1e-12 {
			t.Errorf("end rate = %v, want 1.0", p.RateAt(p.Dur))
		}
	}
}

func TestProfileRateBoundsAndContinuity(t *testing.T) {
	p, err := SolveRamp(30, 12, 0.25, 1.0, 1.0, 3.0)
	if err != nil {
		t.Fatal(err)
	}
	const steps = 2000
	dt := p.Dur / steps
	prev := p.RateAt(0)
	for i := 1; i <= steps; i++ {
		r := p.RateAt(float64(i) * dt)
		if r > 3.0+1e-9 || r < 0.25-1e-9 {
			t.Fatalf("rate %v out of bounds at step %d", r, i)
		}
		if math.Abs(r-prev) > p.Accel*dt+1e-9 {
			t.Fatalf("rate discontinuity at step %d: %v -> %v", i, prev, r)
		}
		prev = r
	}
}

func TestSolveRampInfeasible(t *testing.T) {
	if _, err := SolveRamp(1000, 5, 0.25, 1.0, 0.5, 3.0); err == nil {
		t.Fatal("expected infeasible window to be rejected")
	}
	if _, err := SolveRamp(10, 0, 0.25, 1.0, 0.5, 3.0); err == nil {
		t.Fatal("expected zero duration to be rejected")
	}
}
