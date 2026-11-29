package audiobus

import (
	"errors"
	"fmt"
	"math/big"
	"sort"
)

type TransitionKind string

const (
	StartTransition  TransitionKind = "start"
	PauseTransition  TransitionKind = "pause"
	ResumeTransition TransitionKind = "resume"
	SwitchTransition TransitionKind = "switch"
)

type Transition struct {
	Kind            TransitionKind `json:"kind"`
	Bus             Bus            `json:"bus,omitempty"`
	Device          string         `json:"device,omitempty"`
	AtFrame         float64        `json:"at_frame"`
	SeamErrorFrames float64        `json:"seam_error_frames"`
}

// Session owns the canonical playhead and one clock relation per bus. Starting,
// resuming, and switching all re-anchor against the same exact playhead instead
// of adding a correction to previous offsets.
type Session struct {
	reference  Domain
	devices    map[string]Domain
	busDevices map[Bus]string
	relations  map[Bus]*Relation
	playhead   *big.Rat
	playing    bool
	started    bool
	events     []Transition
}

func NewSession(reference Domain, devices map[string]Domain, busDevices map[Bus]string) (*Session, error) {
	if err := reference.Validate(); err != nil {
		return nil, err
	}
	if len(busDevices) == 0 {
		return nil, errors.New("at least one bus mapping is required")
	}
	for bus, deviceID := range busDevices {
		switch bus {
		case ProgramBus, MonitorBus, RecordBus:
		default:
			return nil, fmt.Errorf("unknown bus %q", bus)
		}
		if _, found := devices[deviceID]; !found {
			return nil, fmt.Errorf("bus %s references unknown device %q", bus, deviceID)
		}
	}
	deviceCopy := make(map[string]Domain, len(devices))
	for id, device := range devices {
		if err := device.Validate(); err != nil {
			return nil, err
		}
		deviceCopy[id] = device
	}
	busCopy := make(map[Bus]string, len(busDevices))
	for bus, deviceID := range busDevices {
		busCopy[bus] = deviceID
	}
	return &Session{
		reference:  reference,
		devices:    deviceCopy,
		busDevices: busCopy,
		relations:  make(map[Bus]*Relation, len(busCopy)),
		playhead:   new(big.Rat),
	}, nil
}

func (s *Session) Start(anchors []BufferRecord, atReferenceFrame int64) error {
	if s.started {
		return errors.New("session has already started")
	}
	relations, err := s.relationsFromAnchors(anchors, ratFromInt64(atReferenceFrame))
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	s.relations = relations
	s.playhead = ratFromInt64(atReferenceFrame)
	s.playing = true
	s.started = true
	s.events = append(s.events, Transition{
		Kind:    StartTransition,
		AtFrame: ratFloat(s.playhead),
	})
	return nil
}

func (s *Session) Pause() error {
	if !s.started {
		return errors.New("cannot pause before start")
	}
	if !s.playing {
		return errors.New("session is already paused")
	}
	s.playing = false
	s.events = append(s.events, Transition{
		Kind:    PauseTransition,
		AtFrame: ratFloat(s.playhead),
	})
	return nil
}

func (s *Session) Resume(anchors []BufferRecord) error {
	if !s.started {
		return errors.New("cannot resume before start")
	}
	if s.playing {
		return errors.New("session is already playing")
	}
	relations, err := s.relationsFromAnchors(anchors, s.playhead)
	if err != nil {
		return fmt.Errorf("resume session: %w", err)
	}
	s.relations = relations
	s.playing = true
	s.events = append(s.events, Transition{
		Kind:    ResumeTransition,
		AtFrame: ratFloat(s.playhead),
	})
	return nil
}

func (s *Session) Switch(record BufferRecord) error {
	if !s.started {
		return errors.New("cannot switch devices before start")
	}
	if err := record.Validate(); err != nil {
		return err
	}
	if _, configured := s.busDevices[record.Bus]; !configured {
		return fmt.Errorf("cannot switch unconfigured bus %q", record.Bus)
	}
	if ratFromInt64(record.ReferenceFrame).Cmp(s.playhead) != 0 {
		return fmt.Errorf(
			"switch record at reference frame %d does not match playhead %s",
			record.ReferenceFrame,
			s.playhead.RatString(),
		)
	}
	device, found := s.devices[record.DeviceID]
	if !found {
		return fmt.Errorf("switch references unknown device %q", record.DeviceID)
	}
	relation, err := NewRelationAt(device, s.reference, ratFromInt64(record.DeviceFrame), s.playhead)
	if err != nil {
		return err
	}

	seam := ratSub(relation.ReferenceFrame(ratFromInt64(record.DeviceFrame)), s.playhead)
	s.relations[record.Bus] = relation
	s.busDevices[record.Bus] = record.DeviceID
	s.events = append(s.events, Transition{
		Kind:            SwitchTransition,
		Bus:             record.Bus,
		Device:          record.DeviceID,
		AtFrame:         ratFloat(s.playhead),
		SeamErrorFrames: ratFloat(seam),
	})
	return nil
}

func (s *Session) Advance(frames int64) error {
	if !s.playing {
		return errors.New("cannot advance while paused")
	}
	if frames < 0 {
		return errors.New("cannot advance by a negative frame count")
	}
	s.playhead = ratAdd(s.playhead, ratFromInt64(frames))
	return nil
}

func (s *Session) Playhead() *big.Rat {
	return cloneRat(s.playhead)
}

func (s *Session) Playing() bool {
	return s.playing
}

func (s *Session) DeviceForBus(bus Bus) (string, bool) {
	device, found := s.busDevices[bus]
	return device, found
}

func (s *Session) DeviceFrame(bus Bus) (*big.Rat, error) {
	relation, found := s.relations[bus]
	if !found {
		return nil, fmt.Errorf("bus %s has no clock relation", bus)
	}
	return relation.DeviceFrame(s.playhead), nil
}

func (s *Session) CanonicalFrame(bus Bus, deviceFrame *big.Rat) (*big.Rat, error) {
	relation, found := s.relations[bus]
	if !found {
		return nil, fmt.Errorf("bus %s has no clock relation", bus)
	}
	return relation.ReferenceFrame(deviceFrame), nil
}

func (s *Session) Events() []Transition {
	result := make([]Transition, len(s.events))
	copy(result, s.events)
	return result
}

func (s *Session) relationsFromAnchors(anchors []BufferRecord, at *big.Rat) (map[Bus]*Relation, error) {
	seen := make(map[Bus]bool, len(s.busDevices))
	relations := make(map[Bus]*Relation, len(s.busDevices))
	for _, anchor := range anchors {
		if err := anchor.Validate(); err != nil {
			return nil, err
		}
		expectedDevice, configured := s.busDevices[anchor.Bus]
		if !configured {
			return nil, fmt.Errorf("anchor uses unconfigured bus %q", anchor.Bus)
		}
		if seen[anchor.Bus] {
			return nil, fmt.Errorf("duplicate anchor for bus %s", anchor.Bus)
		}
		if anchor.DeviceID != expectedDevice {
			return nil, fmt.Errorf(
				"bus %s is assigned to %s, got anchor from %s",
				anchor.Bus,
				expectedDevice,
				anchor.DeviceID,
			)
		}
		if ratFromInt64(anchor.ReferenceFrame).Cmp(at) != 0 {
			return nil, fmt.Errorf(
				"bus %s anchor at reference frame %d does not match playhead %s",
				anchor.Bus,
				anchor.ReferenceFrame,
				at.RatString(),
			)
		}
		device, found := s.devices[anchor.DeviceID]
		if !found {
			return nil, fmt.Errorf("anchor references unknown device %q", anchor.DeviceID)
		}
		relation, err := NewRelationAt(device, s.reference, ratFromInt64(anchor.DeviceFrame), at)
		if err != nil {
			return nil, err
		}
		relations[anchor.Bus] = relation
		seen[anchor.Bus] = true
	}

	missing := make([]string, 0)
	for bus := range s.busDevices {
		if !seen[bus] {
			missing = append(missing, string(bus))
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing anchors for buses: %v", missing)
	}
	return relations, nil
}
