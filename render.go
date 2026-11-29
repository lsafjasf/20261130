package bounceaudit

import "fmt"

type BoundaryState struct {
	Fed   int
	State State
}

type RenderResult struct {
	Samples    []float64
	Final      State
	Boundaries []BoundaryState
}

func RenderRealtime(src []float64, cfg Config, blockSize int) (RenderResult, error) {
	if blockSize <= 0 {
		return RenderResult{}, fmt.Errorf("realtime block size must be positive: %d", blockSize)
	}
	p, err := NewProcessor(cfg)
	if err != nil {
		return RenderResult{}, err
	}

	timeline := cfg.Timeline(len(src))
	out := make([]float64, timeline.RenderSamples)
	boundaries := make([]BoundaryState, 0, blocks(timeline.RenderSamples, blockSize))

	for start := 0; start < timeline.RenderSamples; start += blockSize {
		end := min(start+blockSize, timeline.RenderSamples)
		block := make([]float64, end-start)
		if start < len(src) {
			copy(block, src[start:min(end, len(src))])
		}
		for i, sample := range block {
			out[start+i] = p.Process(sample)
		}
		boundaries = append(boundaries, BoundaryState{Fed: end, State: p.Snapshot()})
	}

	return RenderResult{
		Samples:    out,
		Final:      p.Snapshot(),
		Boundaries: boundaries,
	}, nil
}

func RenderOffline(src []float64, cfg Config, bufferSize int) (RenderResult, error) {
	if bufferSize <= 0 {
		return RenderResult{}, fmt.Errorf("offline buffer size must be positive: %d", bufferSize)
	}
	p, err := NewProcessor(cfg)
	if err != nil {
		return RenderResult{}, err
	}

	timeline := cfg.Timeline(len(src))
	feed := make([]float64, timeline.RenderSamples)
	copy(feed, src)
	out := make([]float64, timeline.RenderSamples)
	boundaries := make([]BoundaryState, 0, blocks(timeline.RenderSamples, bufferSize))

	for start := 0; start < timeline.RenderSamples; start += bufferSize {
		end := min(start+bufferSize, timeline.RenderSamples)
		p.ProcessBlock(feed[start:end], out[start:end])
		boundaries = append(boundaries, BoundaryState{Fed: end, State: p.Snapshot()})
	}

	return RenderResult{
		Samples:    out,
		Final:      p.Snapshot(),
		Boundaries: boundaries,
	}, nil
}

// LegacyBounce deliberately models the faulty offline path: each buffer gets
// a new processor, the exporter trims the reported latency, and the render
// ends at the source boundary without feeding the plugin tail.
func LegacyBounce(src []float64, cfg Config, bufferSize int) (RenderResult, error) {
	if bufferSize <= 0 {
		return RenderResult{}, fmt.Errorf("offline buffer size must be positive: %d", bufferSize)
	}
	if err := cfg.Validate(); err != nil {
		return RenderResult{}, err
	}

	out := make([]float64, len(src))
	boundaries := make([]BoundaryState, 0, blocks(len(src), bufferSize))
	var final State
	for start := 0; start < len(src); start += bufferSize {
		end := min(start+bufferSize, len(src))
		p, err := NewProcessor(cfg)
		if err != nil {
			return RenderResult{}, err
		}
		for i := start; i < end; i++ {
			out[i] = p.Process(src[i])
		}
		final = p.Snapshot()
		boundaries = append(boundaries, BoundaryState{Fed: end, State: final})
	}

	if cfg.Latency < len(out) {
		copy(out, out[cfg.Latency:])
		clear(out[len(out)-cfg.Latency:])
	}
	return RenderResult{Samples: out, Final: final, Boundaries: boundaries}, nil
}

func blocks(samples, blockSize int) int {
	if samples == 0 {
		return 0
	}
	return (samples + blockSize - 1) / blockSize
}
