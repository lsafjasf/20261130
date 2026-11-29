package bounceaudit

import (
	"errors"
	"fmt"
)

// Config describes the deterministic plugin and the export timeline.
//
// Latency is the plugin look-ahead delay. Tail is the number of zero samples
// that must be fed after the source so the delayed signal and the feedback
// echo can drain below the plugin's silence floor.
type Config struct {
	SampleRate int
	Latency    int
	Tail       int
	EchoDelay  int
	Feedback   float64
	Wet        float64
	Attack     float64
	Release    float64
	Ratio      float64
	Makeup     float64
}

func DefaultConfig() Config {
	return Config{
		SampleRate: 48000,
		Latency:    5,
		Tail:       320,
		EchoDelay:  11,
		Feedback:   0.46,
		Wet:        0.38,
		Attack:     0.55,
		Release:    0.11,
		Ratio:      2.2,
		Makeup:     0.92,
	}
}

func (c Config) Validate() error {
	switch {
	case c.SampleRate <= 0:
		return errors.New("sample rate must be positive")
	case c.Latency <= 0:
		return errors.New("plugin latency must be positive")
	case c.EchoDelay <= 0:
		return errors.New("echo delay must be positive")
	case c.Tail < c.Latency+c.EchoDelay:
		return fmt.Errorf("tail %d cannot drain latency %d and echo delay %d", c.Tail, c.Latency, c.EchoDelay)
	case c.Feedback < 0 || c.Feedback >= 1:
		return errors.New("feedback must be in [0, 1)")
	case c.Wet < 0 || c.Wet > 1:
		return errors.New("wet must be in [0, 1]")
	case c.Attack <= 0 || c.Attack > 1:
		return errors.New("attack must be in (0, 1]")
	case c.Release <= 0 || c.Release > 1:
		return errors.New("release must be in (0, 1]")
	case c.Ratio < 0:
		return errors.New("ratio must not be negative")
	case c.Makeup <= 0:
		return errors.New("makeup gain must be positive")
	}
	return nil
}

// Timeline records every boundary that affects a bounce.
type Timeline struct {
	SourceSamples  int
	LatencySamples int
	TailSamples    int
	RenderSamples  int
	SourceEnd      int
	LatencyEnd     int
	TailEnd        int
}

func (c Config) Timeline(sourceSamples int) Timeline {
	return Timeline{
		SourceSamples:  sourceSamples,
		LatencySamples: c.Latency,
		TailSamples:    c.Tail,
		RenderSamples:  sourceSamples + c.Tail,
		SourceEnd:      sourceSamples,
		LatencyEnd:     sourceSamples + c.Latency,
		TailEnd:        sourceSamples + c.Tail,
	}
}
