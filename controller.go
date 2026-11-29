package main

import "errors"

// Controller owns the dual clocks: the live audio clock (fixed 1.0x)
// and the steerable video clock. Alignment is achieved only by
// shaping the video rate; positions are never offset-corrected, so
// any residual lag at cut-out is reported, not hidden.
type Controller struct {
	Audio   *AudioClock
	Video   *VideoClock
	Planner Planner
	Track   SentenceTrack
	plan    *CutPlan
}

func NewController(src TimeSource, videoPos, videoRate float64, pl Planner, tr SentenceTrack) *Controller {
	return &Controller{
		Audio:   NewAudioClock(src),
		Video:   NewVideoClock(src, videoPos, videoRate),
		Planner: pl,
		Track:   tr,
	}
}

// Lag returns how far the video trails the live audio, in
// program-time seconds. It grows at (1 - videoRate) while replaying.
func (c *Controller) Lag() float64 {
	return c.Audio.Position() - c.Video.Position()
}

// PlanCutout schedules a cut-out on a sentence boundary.
func (c *Controller) PlanCutout() (CutPlan, error) {
	plan, err := c.Planner.PlanCutout(c.Audio.Position(), c.Lag(), c.Video.Rate(), c.Track)
	if err != nil {
		return CutPlan{}, err
	}
	c.plan = &plan
	return plan, nil
}

// ExecuteCutout starts the planned rate ramp on the video clock.
func (c *Controller) ExecuteCutout() error {
	if c.plan == nil {
		return errors.New("controller: no cut-out planned")
	}
	c.Video.StartProfile(c.plan.Profile)
	return nil
}

// CutStatus reports whether the planned cut-out instant has been
// reached and the residual lag at that moment. The residual must be
// ~0; it is surfaced for monitoring and never corrected by an offset.
func (c *Controller) CutStatus() (done bool, residual float64) {
	if c.plan == nil {
		return false, c.Lag()
	}
	if c.Audio.Position() < c.plan.CutAt {
		return false, c.Lag()
	}
	return true, c.Lag()
}
