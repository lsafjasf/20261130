package audiobus

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

// BufferRecord is one completed buffer handoff as reported by a device.
// ReferenceFrame and DeviceFrame both identify the first frame in the buffer.
// The clock domains supply the rate ratio; this record supplies the phase.
type BufferRecord struct {
	Bus            Bus    `json:"bus"`
	DeviceID       string `json:"device"`
	Sequence       uint64 `json:"sequence"`
	ReferenceFrame int64  `json:"reference_frame"`
	DeviceFrame    int64  `json:"device_frame"`
	Frames         int64  `json:"frames"`
}

func (r BufferRecord) Validate() error {
	switch r.Bus {
	case ProgramBus, MonitorBus, RecordBus:
	default:
		return fmt.Errorf("unknown bus %q", r.Bus)
	}
	if r.DeviceID == "" {
		return fmt.Errorf("buffer record on %s bus has no device", r.Bus)
	}
	if r.Frames < 0 {
		return fmt.Errorf("buffer record on %s bus has negative frame count", r.Bus)
	}
	return nil
}

// AlignmentConfig declares the reference domain, every device domain, and the
// device currently serving each bus.
type AlignmentConfig struct {
	Reference       Domain            `json:"reference"`
	Devices         map[string]Domain `json:"devices"`
	BusDevices      map[Bus]string    `json:"bus_devices"`
	ToleranceFrames float64           `json:"tolerance_frames"`
}

// BusAlignment summarizes one bus clock segment. Error values are expressed in
// reference-domain frames, not device frames.
type BusAlignment struct {
	Bus                  Bus     `json:"bus"`
	Device               string  `json:"device"`
	Records              int     `json:"records"`
	AnchorReferenceFrame float64 `json:"anchor_reference_frame"`
	MaxAbsErrorFrames    float64 `json:"max_abs_error_frames"`
	RMSAbsErrorFrames    float64 `json:"rms_abs_error_frames"`
	DriftFrames          float64 `json:"drift_frames"`
	DriftPPM             float64 `json:"drift_ppm"`
	Pass                 bool    `json:"pass"`
}

type AlignmentSet struct {
	relations map[Bus]*Relation
	reports   []BusAlignment
	pass      bool
}

func (a *AlignmentSet) Relation(bus Bus) (*Relation, bool) {
	relation, ok := a.relations[bus]
	return relation, ok
}

func (a *AlignmentSet) Reports() []BusAlignment {
	result := make([]BusAlignment, len(a.reports))
	copy(result, a.reports)
	return result
}

func (a *AlignmentSet) Pass() bool {
	return a.pass
}

// BuildAlignment anchors each bus at its first returned buffer. Later records
// are checks against that anchor; they are never folded into it, which prevents
// callback-to-callback error accumulation.
func BuildAlignment(records []BufferRecord, config AlignmentConfig) (*AlignmentSet, error) {
	if err := config.Reference.Validate(); err != nil {
		return nil, err
	}
	if len(config.BusDevices) == 0 {
		return nil, errors.New("at least one bus-to-device mapping is required")
	}
	tolerance := config.ToleranceFrames
	if tolerance <= 0 {
		tolerance = 1
	}

	grouped := make(map[Bus][]BufferRecord)
	for _, record := range records {
		if err := record.Validate(); err != nil {
			return nil, err
		}
		expectedDevice, configured := config.BusDevices[record.Bus]
		if !configured {
			return nil, fmt.Errorf("buffer record uses unconfigured bus %q", record.Bus)
		}
		if record.DeviceID != expectedDevice {
			return nil, fmt.Errorf(
				"bus %s is assigned to %s, got buffer record from %s",
				record.Bus,
				expectedDevice,
				record.DeviceID,
			)
		}
		grouped[record.Bus] = append(grouped[record.Bus], record)
	}

	result := &AlignmentSet{
		relations: make(map[Bus]*Relation, len(config.BusDevices)),
		pass:      true,
	}
	buses := make([]Bus, 0, len(config.BusDevices))
	for bus := range config.BusDevices {
		buses = append(buses, bus)
	}
	sort.Slice(buses, func(i, j int) bool { return buses[i] < buses[j] })

	for _, bus := range buses {
		deviceID := config.BusDevices[bus]
		device, found := config.Devices[deviceID]
		if !found {
			return nil, fmt.Errorf("bus %s references unknown device %q", bus, deviceID)
		}
		busRecords := grouped[bus]
		if len(busRecords) == 0 {
			return nil, fmt.Errorf("bus %s has no buffer-return records", bus)
		}
		sort.SliceStable(busRecords, func(i, j int) bool {
			if busRecords[i].ReferenceFrame == busRecords[j].ReferenceFrame {
				return busRecords[i].Sequence < busRecords[j].Sequence
			}
			return busRecords[i].ReferenceFrame < busRecords[j].ReferenceFrame
		})

		anchor := busRecords[0]
		relation, err := NewRelation(device, config.Reference, anchor.DeviceFrame, anchor.ReferenceFrame)
		if err != nil {
			return nil, fmt.Errorf("anchor %s bus: %w", bus, err)
		}
		result.relations[bus] = relation

		report := diagnoseBus(bus, deviceID, anchor, busRecords, relation, tolerance)
		if !report.Pass {
			result.pass = false
		}
		result.reports = append(result.reports, report)
	}
	return result, nil
}

func diagnoseBus(
	bus Bus,
	deviceID string,
	anchor BufferRecord,
	records []BufferRecord,
	relation *Relation,
	tolerance float64,
) BusAlignment {
	report := BusAlignment{
		Bus:                  bus,
		Device:               deviceID,
		Records:              len(records),
		AnchorReferenceFrame: float64(anchor.ReferenceFrame),
	}

	var sumSquares float64
	var sumX, sumY, sumXX, sumXY float64
	var firstError float64
	for index, record := range records {
		predictedReference := relation.ReferenceFrame(ratFromInt64(record.DeviceFrame))
		errorFrames := ratFloat(ratSub(predictedReference, ratFromInt64(record.ReferenceFrame)))
		if math.Abs(errorFrames) > report.MaxAbsErrorFrames {
			report.MaxAbsErrorFrames = math.Abs(errorFrames)
		}
		sumSquares += errorFrames * errorFrames
		if index == 0 {
			firstError = errorFrames
		}

		x := float64(record.ReferenceFrame - anchor.ReferenceFrame)
		sumX += x
		sumY += errorFrames
		sumXX += x * x
		sumXY += x * errorFrames
	}
	report.RMSAbsErrorFrames = math.Sqrt(sumSquares / float64(len(records)))

	count := float64(len(records))
	denominator := sumXX - sumX*sumX/count
	if denominator > 0 && len(records) >= 2 {
		slope := (sumXY - sumX*sumY/count) / denominator
		span := float64(records[len(records)-1].ReferenceFrame - anchor.ReferenceFrame)
		report.DriftPPM = slope * 1_000_000
		report.DriftFrames = report.DriftPPM * span / 1_000_000
	} else {
		report.DriftFrames = firstError
	}
	report.Pass = report.MaxAbsErrorFrames <= tolerance &&
		math.Abs(report.DriftFrames) <= tolerance
	return report
}
