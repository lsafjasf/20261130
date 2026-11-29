package audiobus

import (
	"errors"
	"fmt"
	"math/big"
)

const ppmScale int64 = 1_000_000

// Bus names the three sample timelines that must stay phase-aligned.
type Bus string

const (
	ProgramBus Bus = "program"
	MonitorBus Bus = "monitor"
	RecordBus  Bus = "record"
)

// Domain describes one device clock relative to a nominal sample rate.
// PPM is the measured frequency error: +10 means the clock runs 10 ppm fast.
type Domain struct {
	ID         string `json:"id"`
	SampleRate int64  `json:"sample_rate"`
	PPM        int64  `json:"ppm"`
}

func (d Domain) Validate() error {
	if d.ID == "" {
		return errors.New("audio clock domain id is required")
	}
	if d.SampleRate <= 0 {
		return fmt.Errorf("audio clock domain %q has invalid sample rate %d", d.ID, d.SampleRate)
	}
	if d.PPM <= -ppmScale {
		return fmt.Errorf("audio clock domain %q has invalid ppm %d", d.ID, d.PPM)
	}
	return nil
}

// framesPerReference returns the exact number of device frames per reference
// frame. Keeping this as a rational avoids per-callback rounding drift.
func (d Domain) framesPerReference(reference Domain) (*big.Rat, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	if err := reference.Validate(); err != nil {
		return nil, err
	}

	num := new(big.Int).Mul(
		big.NewInt(d.SampleRate),
		big.NewInt(ppmScale+d.PPM),
	)
	den := new(big.Int).Mul(
		big.NewInt(reference.SampleRate),
		big.NewInt(ppmScale+reference.PPM),
	)
	return new(big.Rat).SetFrac(num, den), nil
}

func cloneRat(value *big.Rat) *big.Rat {
	return new(big.Rat).Set(value)
}

func ratFromInt64(value int64) *big.Rat {
	return new(big.Rat).SetInt64(value)
}

func ratAdd(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Add(a, b)
}

func ratSub(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Sub(a, b)
}

func ratMul(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Mul(a, b)
}

func ratQuo(a, b *big.Rat) *big.Rat {
	return new(big.Rat).Quo(a, b)
}

func ratFloat(a *big.Rat) float64 {
	value, _ := a.Float64()
	return value
}
