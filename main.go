package main

import (
	"flag"
	"fmt"
	"math"
	"os"
)

func sentenceBounds(first, step float64, n int) []float64 {
	bounds := make([]float64, 0, n)
	b := first
	for i := 0; i < n; i++ {
		bounds = append(bounds, b)
		b += step + 1.5*math.Abs(math.Sin(b))
	}
	return bounds
}

func printRow(ctl *Controller, phase string) {
	fmt.Printf("  t=%7.2f  audio=%8.3f  video=%8.3f  rate=%5.3fx  lag=%8.4f  %s\n",
		ctl.Audio.Position(), ctl.Audio.Position(), ctl.Video.Position(),
		ctl.Video.Rate(), ctl.Lag(), phase)
}

func run() error {
	slow := flag.Float64("slow", 0.25, "slo-mo playback rate during replay")
	maxRate := flag.Float64("maxrate", 3.0, "slo-mo server max playback rate")
	accel := flag.Float64("accel", 0.5, "max rate change per second")
	replayFor := flag.Float64("replay", 20, "wall seconds of slo-mo before cut-out")
	step := flag.Float64("step", 1.0, "simulation print step in seconds")
	flag.Parse()

	src := &manualSource{}
	track := SentenceTrack{Bounds: sentenceBounds(3.5, 3.0, 60)}
	planner := Planner{MaxRate: *maxRate, Accel: *accel, MinDur: 1.0}
	ctl := NewController(src, 0, *slow, planner, track)

	fmt.Printf("phase 1: slo-mo replay at %.2fx, live audio at 1.00x (dual clocks)\n", *slow)
	for src.Now() < *replayFor {
		src.Advance(*step)
		printRow(ctl, "replay")
	}

	plan, err := ctl.PlanCutout()
	if err != nil {
		return err
	}
	if !track.IsBoundary(plan.CutAt) {
		return fmt.Errorf("cut-out at %.3f is not a sentence boundary", plan.CutAt)
	}
	fmt.Printf("phase 2: cut-out planned at t=%.2f (sentence boundary), peak rate %.3fx, ramp %.2fs\n",
		plan.CutAt, plan.Profile.PeakRate, plan.Profile.Dur)
	if err := ctl.ExecuteCutout(); err != nil {
		return err
	}
	for {
		remaining := plan.CutAt - ctl.Audio.Position()
		if remaining <= 0 {
			break
		}
		src.Advance(math.Min(*step, remaining))
		printRow(ctl, "ramp")
	}

	done, residual := ctl.CutStatus()
	if !done {
		return fmt.Errorf("cut-out did not complete")
	}
	fmt.Printf("phase 3: cut out at t=%.2f, residual lag %.2e s (reported, not offset)\n",
		ctl.Audio.Position(), residual)
	if math.Abs(residual) > 1e-6 {
		return fmt.Errorf("residual lag %.6f exceeds tolerance", residual)
	}
	for i := 0; i < 3; i++ {
		src.Advance(*step)
		printRow(ctl, "live")
	}
	fmt.Println("ok: video rejoined live at 1.00x, audio never re-timed, zero global offset")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
