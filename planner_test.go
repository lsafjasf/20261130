package main

import (
	"math"
	"testing"
)

func TestPlanCutoutLandsOnSentenceBoundary(t *testing.T) {
	track := SentenceTrack{Bounds: sentenceBounds(3.5, 3.0, 60)}
	pl := Planner{MaxRate: 3.0, Accel: 0.5, MinDur: 1.0}
	plan, err := pl.PlanCutout(20.0, 15.0, 0.25, track)
	if err != nil {
		t.Fatal(err)
	}
	if !track.IsBoundary(plan.CutAt) {
		t.Fatalf("cut at %.6f is not a sentence boundary", plan.CutAt)
	}
	// The video can close the lag at no more than MaxRate-1 relative
	// to the live audio, so the ramp needs lag/(MaxRate-1) seconds.
	if d := plan.CutAt - 20.0; d < 15.0/(3.0-1.0)-1e-9 {
		t.Fatalf("ramp duration %.4f shorter than physically feasible", d)
	}
	want := 15.0 + (plan.CutAt - 20.0)
	if got := plan.Profile.Advance(plan.Profile.Dur); math.Abs(got-want) > 1e-9 {
		t.Fatalf("profile advance %.9f, want %.9f (lag plus elapsed live time)", got, want)
	}
}

func TestPlanCutoutNoFeasibleBoundary(t *testing.T) {
	track := SentenceTrack{Bounds: []float64{21, 22, 23}}
	pl := Planner{MaxRate: 3.0, Accel: 0.5, MinDur: 1.0}
	if _, err := pl.PlanCutout(20.0, 15.0, 0.25, track); err == nil {
		t.Fatal("expected error when no boundary allows a feasible ramp")
	}
}

func TestPlanCutoutRejectsVideoAheadOfLive(t *testing.T) {
	track := SentenceTrack{Bounds: sentenceBounds(3.5, 3.0, 60)}
	pl := Planner{MaxRate: 3.0, Accel: 0.5, MinDur: 1.0}
	if _, err := pl.PlanCutout(20.0, -1.0, 1.0, track); err == nil {
		t.Fatal("expected error when video is ahead of live")
	}
}
