package audiobus

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type ScenarioEvent struct {
	AtFrame           int64  `json:"at_frame"`
	Kind              string `json:"kind"`
	Bus               Bus    `json:"bus,omitempty"`
	Device            string `json:"device,omitempty"`
	AnchorDeviceFrame *int64 `json:"anchor_device_frame,omitempty"`
	PauseGapFrames    int64  `json:"pause_gap_frames,omitempty"`
}

type Scenario struct {
	Name                string          `json:"name"`
	Reference           Domain          `json:"reference"`
	Devices             []Domain        `json:"devices"`
	Buses               map[Bus]string  `json:"buses"`
	BufferFrames        int64           `json:"buffer_frames"`
	StartFrame          int64           `json:"start_frame"`
	DurationFrames      int64           `json:"duration_frames"`
	ToleranceFrames     float64         `json:"tolerance_frames"`
	InitialDeviceFrames map[Bus]int64   `json:"initial_device_frames"`
	Events              []ScenarioEvent `json:"events"`
}

type ScenarioBusReport struct {
	Segment int `json:"segment"`
	BusAlignment
}

type ScenarioReport struct {
	Name                     string              `json:"name"`
	Status                   string              `json:"status"`
	Records                  int                 `json:"records"`
	BusSegments              []ScenarioBusReport `json:"bus_segments"`
	Transitions              []Transition        `json:"transitions"`
	MaxAlignmentErrorFrames  float64             `json:"max_alignment_error_frames"`
	MaxTransitionSeamFrames  float64             `json:"max_transition_seam_frames"`
	MaxCumulativeDriftFrames float64             `json:"max_cumulative_drift_frames"`
	ToleranceFrames          float64             `json:"tolerance_frames"`
	Pass                     bool                `json:"pass"`
}

type recordSegment struct {
	bus      Bus
	deviceID string
	records  []BufferRecord
}

func RunScenario(scenario Scenario) (ScenarioReport, error) {
	report := ScenarioReport{Name: scenario.Name}
	if err := validateScenario(&scenario); err != nil {
		return report, err
	}
	scenario.Buses = cloneBusDevices(scenario.Buses)

	devices := make(map[string]Domain, len(scenario.Devices))
	for _, device := range scenario.Devices {
		devices[device.ID] = device
	}
	session, err := NewSession(scenario.Reference, devices, scenario.Buses)
	if err != nil {
		return report, err
	}

	start := ratFromInt64(scenario.StartFrame)
	trueRelations := make(map[Bus]*Relation, len(scenario.Buses))
	segments := make([]recordSegment, 0, len(scenario.Buses))
	currentSegment := make(map[Bus]int, len(scenario.Buses))
	var anchors []BufferRecord
	var sequence uint64
	for _, bus := range sortedBuses(scenario.Buses) {
		deviceID := scenario.Buses[bus]
		device := devices[deviceID]
		deviceFrame := defaultInitialFrame(scenario.InitialDeviceFrames, bus)
		relation, relationErr := NewRelationAt(device, scenario.Reference, ratFromInt64(deviceFrame), start)
		if relationErr != nil {
			return report, relationErr
		}
		trueRelations[bus] = relation
		anchor := BufferRecord{
			Bus:            bus,
			DeviceID:       deviceID,
			Sequence:       sequence,
			ReferenceFrame: scenario.StartFrame,
			DeviceFrame:    deviceFrame,
		}
		sequence++
		anchors = append(anchors, anchor)
		currentSegment[bus] = len(segments)
		segments = append(segments, recordSegment{bus: bus, deviceID: deviceID, records: []BufferRecord{anchor}})
	}
	if err := session.Start(anchors, scenario.StartFrame); err != nil {
		return report, err
	}

	events := append([]ScenarioEvent(nil), scenario.Events...)
	sort.SliceStable(events, func(i, j int) bool { return events[i].AtFrame < events[j].AtFrame })
	current := scenario.StartFrame
	eventIndex := 0
	end := scenario.StartFrame + scenario.DurationFrames

	for current < end {
		if eventIndex < len(events) && events[eventIndex].AtFrame < current {
			return report, fmt.Errorf("event at frame %d is behind simulation cursor %d", events[eventIndex].AtFrame, current)
		}
		if eventIndex < len(events) && events[eventIndex].AtFrame == current {
			if err := applyScenarioEvent(
				session,
				&events[eventIndex],
				current,
				scenario,
				devices,
				trueRelations,
				&segments,
				currentSegment,
				&sequence,
			); err != nil {
				return report, err
			}
			eventIndex++
			continue
		}

		next := end
		if eventIndex < len(events) && events[eventIndex].AtFrame < next {
			next = events[eventIndex].AtFrame
		}
		step := minInt64(scenario.BufferFrames, next-current)
		if !session.Playing() {
			return report, fmt.Errorf(
				"playhead is paused at frame %d but next event is at frame %d; resume at the same playhead",
				current,
				next,
			)
		}
		if err := session.Advance(step); err != nil {
			return report, err
		}
		current += step
		for _, bus := range sortedBuses(scenario.Buses) {
			deviceFrame := roundRat(trueRelations[bus].DeviceFrame(ratFromInt64(current)))
			record := BufferRecord{
				Bus:            bus,
				DeviceID:       scenario.Buses[bus],
				Sequence:       sequence,
				ReferenceFrame: current,
				DeviceFrame:    deviceFrame,
				Frames:         step,
			}
			sequence++
			index := currentSegment[bus]
			segments[index].records = append(segments[index].records, record)
		}
	}
	for eventIndex < len(events) && events[eventIndex].AtFrame == current {
		if err := applyScenarioEvent(
			session,
			&events[eventIndex],
			current,
			scenario,
			devices,
			trueRelations,
			&segments,
			currentSegment,
			&sequence,
		); err != nil {
			return report, err
		}
		eventIndex++
	}
	if eventIndex != len(events) {
		return report, fmt.Errorf("event at frame %d is after scenario end %d", events[eventIndex].AtFrame, end)
	}

	return buildScenarioReport(report, scenario, segments, session.Events())
}

func validateScenario(scenario *Scenario) error {
	if err := scenario.Reference.Validate(); err != nil {
		return err
	}
	if len(scenario.Devices) == 0 {
		return errors.New("scenario must declare at least one device clock domain")
	}
	if len(scenario.Buses) == 0 {
		return errors.New("scenario must map at least one bus")
	}
	if scenario.BufferFrames <= 0 {
		return errors.New("buffer_frames must be positive")
	}
	if scenario.DurationFrames <= 0 {
		return errors.New("duration_frames must be positive")
	}
	if scenario.ToleranceFrames <= 0 {
		scenario.ToleranceFrames = 1
	}

	devices := make(map[string]bool, len(scenario.Devices))
	for _, device := range scenario.Devices {
		if err := device.Validate(); err != nil {
			return err
		}
		if devices[device.ID] {
			return fmt.Errorf("duplicate device clock domain %q", device.ID)
		}
		devices[device.ID] = true
	}
	for bus, deviceID := range scenario.Buses {
		switch bus {
		case ProgramBus, MonitorBus, RecordBus:
		default:
			return fmt.Errorf("unknown bus %q", bus)
		}
		if !devices[deviceID] {
			return fmt.Errorf("bus %s references unknown device %q", bus, deviceID)
		}
	}
	for bus := range scenario.InitialDeviceFrames {
		if _, configured := scenario.Buses[bus]; !configured {
			return fmt.Errorf("initial device frame supplied for unconfigured bus %q", bus)
		}
	}

	end := scenario.StartFrame + scenario.DurationFrames
	for index, event := range scenario.Events {
		if event.AtFrame < scenario.StartFrame || event.AtFrame > end {
			return fmt.Errorf("event %d frame %d is outside scenario range [%d,%d]", index, event.AtFrame, scenario.StartFrame, end)
		}
		switch event.Kind {
		case "pause":
		case "resume":
			if event.PauseGapFrames < 0 {
				return fmt.Errorf("resume event %d has negative pause_gap_frames", index)
			}
		case "switch":
			if _, configured := scenario.Buses[event.Bus]; !configured {
				return fmt.Errorf("switch event %d references unconfigured bus %q", index, event.Bus)
			}
			if !devices[event.Device] {
				return fmt.Errorf("switch event %d references unknown device %q", index, event.Device)
			}
		default:
			return fmt.Errorf("event %d has unknown kind %q", index, event.Kind)
		}
	}
	return nil
}

func applyScenarioEvent(
	session *Session,
	event *ScenarioEvent,
	current int64,
	scenario Scenario,
	devices map[string]Domain,
	trueRelations map[Bus]*Relation,
	segments *[]recordSegment,
	currentSegment map[Bus]int,
	sequence *uint64,
) error {
	switch event.Kind {
	case "pause":
		return session.Pause()
	case "resume":
		if session.Playing() {
			return errors.New("resume event encountered while session is already playing")
		}
		anchors := make([]BufferRecord, 0, len(scenario.Buses))
		for _, bus := range sortedBuses(scenario.Buses) {
			oldRelation := trueRelations[bus]
			deviceFrame := oldRelation.DeviceFrame(ratFromInt64(current))
			if event.PauseGapFrames > 0 {
				ratio := oldRelation.FramesPerReference()
				deviceFrame = ratAdd(deviceFrame, ratMul(ratFromInt64(event.PauseGapFrames), ratio))
			}
			roundedDevice := roundRat(deviceFrame)
			deviceID := scenario.Buses[bus]
			relation, err := NewRelationAt(
				devices[deviceID],
				scenario.Reference,
				ratFromInt64(roundedDevice),
				ratFromInt64(current),
			)
			if err != nil {
				return err
			}
			trueRelations[bus] = relation
			anchor := BufferRecord{
				Bus:            bus,
				DeviceID:       deviceID,
				Sequence:       *sequence,
				ReferenceFrame: current,
				DeviceFrame:    roundedDevice,
			}
			*sequence = *sequence + 1
			anchors = append(anchors, anchor)
			currentSegment[bus] = len(*segments)
			*segments = append(*segments, recordSegment{
				bus:      bus,
				deviceID: deviceID,
				records:  []BufferRecord{anchor},
			})
		}
		return session.Resume(anchors)
	case "switch":
		deviceID := event.Device
		device, found := devices[deviceID]
		if !found {
			return fmt.Errorf("switch references unknown device %q", deviceID)
		}
		var anchorDeviceFrame int64
		if event.AnchorDeviceFrame != nil {
			anchorDeviceFrame = *event.AnchorDeviceFrame
		} else {
			anchorDeviceFrame = defaultSwitchFrame(current, event.Bus)
		}
		relation, err := NewRelationAt(
			device,
			scenario.Reference,
			ratFromInt64(anchorDeviceFrame),
			ratFromInt64(current),
		)
		if err != nil {
			return err
		}
		record := BufferRecord{
			Bus:            event.Bus,
			DeviceID:       deviceID,
			Sequence:       *sequence,
			ReferenceFrame: current,
			DeviceFrame:    anchorDeviceFrame,
		}
		*sequence = *sequence + 1
		if err := session.Switch(record); err != nil {
			return err
		}
		scenario.Buses[event.Bus] = deviceID
		trueRelations[event.Bus] = relation
		currentSegment[event.Bus] = len(*segments)
		*segments = append(*segments, recordSegment{
			bus:      event.Bus,
			deviceID: deviceID,
			records:  []BufferRecord{record},
		})
		return nil
	default:
		return fmt.Errorf("unsupported scenario event %q", event.Kind)
	}
}

func buildScenarioReport(
	report ScenarioReport,
	scenario Scenario,
	segments []recordSegment,
	transitions []Transition,
) (ScenarioReport, error) {
	devices := make(map[string]Domain, len(scenario.Devices))
	for _, device := range scenario.Devices {
		devices[device.ID] = device
	}
	report.ToleranceFrames = scenario.ToleranceFrames
	segmentNumber := make(map[Bus]int)
	passed := true
	for _, segment := range segments {
		alignment, err := BuildAlignment(segment.records, AlignmentConfig{
			Reference:       scenario.Reference,
			Devices:         devices,
			BusDevices:      map[Bus]string{segment.bus: segment.deviceID},
			ToleranceFrames: scenario.ToleranceFrames,
		})
		if err != nil {
			return report, fmt.Errorf("align %s bus segment: %w", segment.bus, err)
		}
		busReport := alignment.Reports()[0]
		report.BusSegments = append(report.BusSegments, ScenarioBusReport{
			Segment:      segmentNumber[segment.bus],
			BusAlignment: busReport,
		})
		segmentNumber[segment.bus]++
		report.Records += busReport.Records
		if busReport.MaxAbsErrorFrames > report.MaxAlignmentErrorFrames {
			report.MaxAlignmentErrorFrames = busReport.MaxAbsErrorFrames
		}
		if math.Abs(busReport.DriftFrames) > report.MaxCumulativeDriftFrames {
			report.MaxCumulativeDriftFrames = math.Abs(busReport.DriftFrames)
		}
		if !busReport.Pass {
			passed = false
		}
	}
	sort.SliceStable(report.BusSegments, func(i, j int) bool {
		left, right := report.BusSegments[i], report.BusSegments[j]
		if busRank(left.Bus) == busRank(right.Bus) {
			return left.Segment < right.Segment
		}
		return busRank(left.Bus) < busRank(right.Bus)
	})
	if report.MaxCumulativeDriftFrames > scenario.ToleranceFrames {
		passed = false
	}

	report.Transitions = append([]Transition(nil), transitions...)
	for _, transition := range report.Transitions {
		if math.Abs(transition.SeamErrorFrames) > report.MaxTransitionSeamFrames {
			report.MaxTransitionSeamFrames = math.Abs(transition.SeamErrorFrames)
		}
	}
	if report.MaxTransitionSeamFrames > scenario.ToleranceFrames {
		passed = false
	}
	report.Pass = passed
	if passed {
		report.Status = "pass"
	} else {
		report.Status = "fail"
	}
	return report, nil
}

func defaultInitialFrame(initial map[Bus]int64, bus Bus) int64 {
	if value, found := initial[bus]; found {
		return value
	}
	switch bus {
	case ProgramBus:
		return 480_000
	case MonitorBus:
		return 479_963
	case RecordBus:
		return 480_053
	default:
		return 0
	}
}

func defaultSwitchFrame(current int64, bus Bus) int64 {
	offset := int64(0)
	switch bus {
	case ProgramBus:
		offset = 11
	case MonitorBus:
		offset = 29
	case RecordBus:
		offset = 47
	}
	return current*3 + 777_000 + offset
}

func sortedBuses(buses map[Bus]string) []Bus {
	result := make([]Bus, 0, len(buses))
	for bus := range buses {
		result = append(result, bus)
	}
	sort.Slice(result, func(i, j int) bool { return result[i] < result[j] })
	return result
}

func cloneBusDevices(buses map[Bus]string) map[Bus]string {
	result := make(map[Bus]string, len(buses))
	for bus, device := range buses {
		result[bus] = device
	}
	return result
}

func busRank(bus Bus) int {
	switch bus {
	case ProgramBus:
		return 0
	case MonitorBus:
		return 1
	case RecordBus:
		return 2
	default:
		return 3
	}
}

func minInt64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}
