package bounceaudit

import "math"

const silenceFloor = 1e-9

// State is the complete state that must survive both realtime callback
// boundaries and offline buffer boundaries.
type State struct {
	Fed      int
	DelayPos int
	EchoPos  int
	Envelope float64
}

type Processor struct {
	cfg      Config
	delay    []float64
	delayPos int
	echo     []float64
	echoPos  int
	envelope float64
	fed      int
}

func NewProcessor(cfg Config) (*Processor, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &Processor{
		cfg:   cfg,
		delay: make([]float64, cfg.Latency),
		echo:  make([]float64, cfg.EchoDelay),
	}, nil
}

func (p *Processor) Process(x float64) float64 {
	delayed := p.delay[p.delayPos]
	p.delay[p.delayPos] = x
	p.delayPos++
	if p.delayPos == len(p.delay) {
		p.delayPos = 0
	}

	peak := math.Abs(x)
	coefficient := p.cfg.Attack
	if peak < p.envelope {
		coefficient = p.cfg.Release
	}
	p.envelope += coefficient * (peak - p.envelope)
	if p.envelope < 1e-15 {
		p.envelope = 0
	}

	gain := p.cfg.Makeup / (1 + p.cfg.Ratio*p.envelope)
	dry := delayed * gain
	echoOut := p.echo[p.echoPos]
	echoWrite := dry + echoOut*p.cfg.Feedback
	if math.Abs(echoWrite) < silenceFloor {
		echoWrite = 0
	}
	p.echo[p.echoPos] = echoWrite
	p.echoPos++
	if p.echoPos == len(p.echo) {
		p.echoPos = 0
	}
	p.fed++

	out := dry + echoOut*p.cfg.Wet
	if math.Abs(out) < silenceFloor {
		return 0
	}
	return out
}

func (p *Processor) ProcessBlock(src, dst []float64) {
	for i, sample := range src {
		dst[i] = p.Process(sample)
	}
}

func (p *Processor) Snapshot() State {
	return State{
		Fed:      p.fed,
		DelayPos: p.delayPos,
		EchoPos:  p.echoPos,
		Envelope: p.envelope,
	}
}
