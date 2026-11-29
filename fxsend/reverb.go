package fxsend

// comb is a feedback comb filter: y[n] = x[n] + g*y[n-d].
type comb struct {
	buf []float32
	idx int
	g   float32
}

func newComb(delay int, g float32) *comb {
	if delay < 1 {
		delay = 1
	}
	return &comb{buf: make([]float32, delay), g: g}
}

func (c *comb) process(in float32) float32 {
	out := c.buf[c.idx]
	c.buf[c.idx] = in + c.g*out
	c.idx++
	if c.idx == len(c.buf) {
		c.idx = 0
	}
	return out
}

// allpass is a Schroeder all-pass diffusion stage.
type allpass struct {
	buf []float32
	idx int
	g   float32
}

func newAllpass(delay int, g float32) *allpass {
	if delay < 1 {
		delay = 1
	}
	return &allpass{buf: make([]float32, delay), g: g}
}

func (a *allpass) process(in float32) float32 {
	buffered := a.buf[a.idx]
	out := -a.g*in + buffered
	a.buf[a.idx] = in + a.g*buffered
	a.idx++
	if a.idx == len(a.buf) {
		a.idx = 0
	}
	return out
}

// Reverb is a small Schroeder-style feedback reverb. Its delay lines hold
// the tail energy between calls, so any discontinuity in the incoming send
// stream is audible as a sudden change in decay length.
type Reverb struct {
	combs   []*comb
	allpass []*allpass
	combMix float32
}

// ReverbConfig describes a reverb in physical time units.
type ReverbConfig struct {
	SampleRate   int
	CombDelayMS  []float32
	CombFeedback float32
	APDelayMS    []float32
	APFeedback   float32
}

// DefaultReverbConfig returns a compact but genuinely reverberant setup.
func DefaultReverbConfig(sampleRate int) ReverbConfig {
	return ReverbConfig{
		SampleRate:   sampleRate,
		CombDelayMS:  []float32{29.7, 37.1, 41.1, 43.7},
		CombFeedback: 0.84,
		APDelayMS:    []float32{5.0, 1.7},
		APFeedback:   0.5,
	}
}

// NewReverb constructs a reverb from cfg.
func NewReverb(cfg ReverbConfig) *Reverb {
	if cfg.SampleRate <= 0 {
		cfg.SampleRate = 48000
	}
	r := &Reverb{}
	for _, ms := range cfg.CombDelayMS {
		d := int(float64(ms) * float64(cfg.SampleRate) / 1000.0)
		r.combs = append(r.combs, newComb(d, cfg.CombFeedback))
	}
	for _, ms := range cfg.APDelayMS {
		d := int(float64(ms) * float64(cfg.SampleRate) / 1000.0)
		r.allpass = append(r.allpass, newAllpass(d, cfg.APFeedback))
	}
	if len(r.combs) > 0 {
		r.combMix = 1 / float32(len(r.combs))
	}
	return r
}

// Process implements Effect.
func (r *Reverb) Process(in float32) float32 {
	var mixed float32
	for _, c := range r.combs {
		mixed += c.process(in) * r.combMix
	}
	out := mixed
	for _, a := range r.allpass {
		out = a.process(out)
	}
	return out
}

// Energy returns the sum of squared samples held in the delay lines. It
// quantifies the currently stored tail; a continuous input makes this decay
// smoothly, while a hard level step perturbs it abruptly.
func (r *Reverb) Energy() float64 {
	var e float64
	for _, c := range r.combs {
		for _, v := range c.buf {
			e += float64(v) * float64(v)
		}
	}
	for _, a := range r.allpass {
		for _, v := range a.buf {
			e += float64(v) * float64(v)
		}
	}
	return e
}
