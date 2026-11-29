// Package vca implements sample-accurate VCA gain composition.
//
// Membership is captured in an immutable snapshot. Each VCA gain is applied
// once to a channel, regardless of how many membership paths connect the VCA
// to that channel. A channel's own fader is also applied exactly once.
package vca

import (
	"errors"
	"fmt"
)

// GroupID identifies a VCA group.
type GroupID string

// ChannelID identifies an audio channel, such as dialogue, music, or effects.
type ChannelID string

// MemberKind identifies the kind of object stored in a VCA membership.
type MemberKind uint8

const (
	// MemberChannel is a direct audio channel member.
	MemberChannel MemberKind = iota + 1
	// MemberVCA is a nested VCA group member.
	MemberVCA
)

func (k MemberKind) String() string {
	switch k {
	case MemberChannel:
		return "channel"
	case MemberVCA:
		return "vca"
	default:
		return "unknown"
	}
}

// Member is one direct member of a VCA group.
type Member struct {
	Kind MemberKind
	ID   string
}

// ChannelMember returns a channel membership descriptor.
func ChannelMember(id ChannelID) Member {
	return Member{Kind: MemberChannel, ID: string(id)}
}

// VCAMember returns a nested VCA membership descriptor.
func VCAMember(id GroupID) Member {
	return Member{Kind: MemberVCA, ID: string(id)}
}

var (
	// ErrUnknownVCA is returned when a VCA group does not exist.
	ErrUnknownVCA = errors.New("vca: unknown VCA group")
	// ErrUnknownChannel is returned when a channel does not exist.
	ErrUnknownChannel = errors.New("vca: unknown channel")
	// ErrDuplicateID is returned when an ID is added twice.
	ErrDuplicateID = errors.New("vca: duplicate ID")
	// ErrInvalidID is returned for an empty identifier.
	ErrInvalidID = errors.New("vca: empty ID")
	// ErrInvalidGain is returned for negative, NaN, or infinite fader values.
	ErrInvalidGain = errors.New("vca: invalid gain")
	// ErrCycle indicates that VCA membership contains a directed cycle.
	ErrCycle = errors.New("vca: VCA membership contains a cycle")
	// ErrNilSnapshot is returned when a mixer is created without a topology.
	ErrNilSnapshot = errors.New("vca: nil topology snapshot")
)

// CycleError reports one directed cycle in the VCA graph.
//
// Path starts and ends with the same group, for example [A B C A].
type CycleError struct {
	Path []GroupID
}

func (e *CycleError) Error() string {
	return fmt.Sprintf("%v: %v", ErrCycle, e.Path)
}

// Unwrap allows errors.Is(err, ErrCycle).
func (e *CycleError) Unwrap() error {
	return ErrCycle
}

// GainUpdate atomically changes any subset of channel and VCA faders.
//
// Values are linear amplitude multipliers. Omitted IDs keep their current
// values. A nil map is treated as an empty update.
type GainUpdate struct {
	Channels map[ChannelID]float64
	VCAs     map[GroupID]float64
}

// GainFrame contains the composed gain for every channel and VCA.
//
// VCA gains include their own fader and all controlling ancestor VCAs.
// Channel gains include their own fader and every controlling VCA. Each VCA
// and each channel fader contributes exactly once.
type GainFrame struct {
	Channels map[ChannelID]float64
	VCAs     map[GroupID]float64
}
