// Package main implements a tally state machine for a video switcher.
//
// It models four buses (preview, program, aux, record), switch latency,
// link loss/recovery, and cutback, and reports which cameras are truly
// lit at every moment in time.
package main

import "fmt"

// BusID identifies a switcher bus.
type BusID int

const (
	BusPreview BusID = iota
	BusProgram
	BusAux
	BusRecord
	numBuses
)

func (b BusID) String() string {
	switch b {
	case BusPreview:
		return "PVW"
	case BusProgram:
		return "PGM"
	case BusAux:
		return "AUX"
	case BusRecord:
		return "REC"
	}
	return "?"
}

// Color is the tally light color a camera shows. Priority when several
// buses select the same camera: Red > Yellow > Green.
type Color int

const (
	Off    Color = iota
	Green        // preview
	Yellow       // aux
	Red          // program / record
)

func (c Color) String() string {
	switch c {
	case Green:
		return "GREEN"
	case Yellow:
		return "YELLOW"
	case Red:
		return "RED"
	}
	return "off"
}

// busColor is the tally color contributed by each bus.
var busColor = [numBuses]Color{
	BusPreview: Green,
	BusProgram: Red,
	BusAux:     Yellow,
	BusRecord:  Red,
}

// LinkState describes the control link to the switcher.
type LinkState int

const (
	LinkUp LinkState = iota
	// LinkHold: link just went down; last known tallies are held for a
	// grace period because the switcher may still be live.
	LinkHold
	// LinkDown: hold expired; tally state is unknown, all lights dropped.
	LinkDown
)

func (l LinkState) String() string {
	switch l {
	case LinkUp:
		return "UP"
	case LinkHold:
		return "HOLD"
	}
	return "DOWN"
}

// bus is the per-bus state machine.
//
//	out:     source currently on the bus output (what really lights tally)
//	pending: in-flight transition, applied at completeAt (zero = none)
//	last:    previous stable source, used by cutback
type bus struct {
	out        int
	pending    bool
	pendTo     int
	completeAt int64
	last       int
}

func (b *bus) String() string {
	if b.pending {
		return fmt.Sprintf("cam%d->cam%d@%d", b.out, b.pendTo, b.completeAt)
	}
	return fmt.Sprintf("cam%d", b.out)
}
