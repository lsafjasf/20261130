package main

import (
	"math"
	"testing"
)

func TestVideoClockIntegratesRateOnly(t *testing.T) {
	src := &manualSource{}
	v := NewVideoClock(src, 0, 0.25)
	src.Advance(10)
	if got := v.Position(); got != 2.5 {
		t.Fatalf("position %.6f, want 2.5 (pure rate integration)", got)
	}
	v.SetRate(2.0)
	src.Advance(3)
	if got := v.Position(); got != 8.5 {
		t.Fatalf("position %.6f, want 8.5", got)
	}
}

func TestAudioClockNeverReTimed(t *testing.T) {
	src := &manualSource{}
	a := NewAudioClock(src)
	src.Advance(7.25)
	if got := a.Position(); got != 7.25 {
		t.Fatalf("audio position %.6f, want 7.25 (fixed 1.0x)", got)
	}
}

func TestExecuteCutoutWithoutPlan(t *testing.T) {
	src := &manualSource{}
	ctl := NewController(src, 0, 0.25, Planner{}, SentenceTrack{})
	if err := ctl.ExecuteCutout(); err == nil {
		t.Fatal("expected error when executing without a plan")
	}
}

func TestDualClockCutoutZeroResidual(t *testing.T) {
	src := &manualSource{}
	track := SentenceTrack{Bounds: sentenceBounds(3.5, 3.0, 60)}
	ctl := NewController(src, 0, 0.25, Planner{MaxRate: 3.0, Accel: 0.5, MinDur: 1.0}, track)
	src.Advance(20)
	if lag := ctl.Lag(); math.Abs(lag-15.0) > 1e-9 {
		t.Fatalf("lag after replay %.9f, want 15.0", lag)
	}
	plan, err := ctl.PlanCutout()
	if err != nil {
		t.Fatal(err)
	}
	if !track.IsBoundary(plan.CutAt) {
		t.Fatalf("cut at %.6f is not a sentence boundary", plan.CutAt)
	}
	if err := ctl.ExecuteCutout(); err != nil {
		t.Fatal(err)
	}
	src.Advance(plan.CutAt - ctl.Audio.Position())
	done, residual := ctl.CutStatus()
	if !done {
		t.Fatal("cut-out not complete at planned instant")
	}
	if math.Abs(residual) > 1e-9 {
		t.Fatalf("residual lag %.3e exceeds 1e-9", residual)
	}
	if r := ctl.Video.Rate(); math.Abs(r-1.0) > 1e-12 {
		t.Fatalf("video rate %.9f after cut-out, want 1.0", r)
	}
	before := ctl.Lag()
	src.Advance(5)
	if math.Abs(ctl.Lag()-before) > 1e-9 {
		t.Fatalf("lag drifted after cut-out: %.9f -> %.9f", before, ctl.Lag())
	}
}
