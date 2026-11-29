package audiobus

import (
	"math"
	"testing"
)

func makeBusRecords(
	t *testing.T,
	bus Bus,
	device Domain,
	reference Domain,
	deviceAnchor int64,
	referenceStart int64,
	durationFrames int64,
	blockFrames int64,
) []BufferRecord {
	t.Helper()
	relation, err := NewRelation(device, reference, deviceAnchor, referenceStart)
	if err != nil {
		t.Fatal(err)
	}
	var records []BufferRecord
	var sequence uint64
	for offset := int64(0); offset <= durationFrames; offset += blockFrames {
		referenceFrame := referenceStart + offset
		deviceFrame := roundRat(relation.DeviceFrame(ratFromInt64(referenceFrame)))
		records = append(records, BufferRecord{
			Bus:            bus,
			DeviceID:       device.ID,
			Sequence:       sequence,
			ReferenceFrame: referenceFrame,
			DeviceFrame:    deviceFrame,
			Frames:         blockFrames,
		})
		sequence++
	}
	return records
}

func TestBuildAlignmentHasBoundedErrorWithoutAccumulation(t *testing.T) {
	reference := testReference()
	device := testDevices()["monitor-dac"]
	records := makeBusRecords(t, MonitorBus, device, reference, 479_963, 0, 48_000*60, 128)

	result, err := BuildAlignment(records, AlignmentConfig{
		Reference:       reference,
		Devices:         testDevices(),
		BusDevices:      map[Bus]string{MonitorBus: device.ID},
		ToleranceFrames: 0.51,
	})
	if err != nil {
		t.Fatal(err)
	}
	report := result.Reports()[0]
	if !result.Pass() || !report.Pass {
		t.Fatalf("alignment failed: %+v", report)
	}
	if report.MaxAbsErrorFrames > 0.51 {
		t.Fatalf("error exceeded quantization bound: %+v", report)
	}
	if math.Abs(report.DriftFrames) > 0.01 {
		t.Fatalf("error accumulated over one minute: %+v", report)
	}
}

func TestBuildAlignmentDetectsWrongClockRate(t *testing.T) {
	reference := testReference()
	actualDevice := testDevices()["monitor-dac"]
	configuredDevice := actualDevice
	configuredDevice.PPM = 0
	records := makeBusRecords(t, MonitorBus, actualDevice, reference, 100_000, 0, 48_000*60, 256)

	result, err := BuildAlignment(records, AlignmentConfig{
		Reference: reference,
		Devices: map[string]Domain{
			configuredDevice.ID: configuredDevice,
		},
		BusDevices:      map[Bus]string{MonitorBus: configuredDevice.ID},
		ToleranceFrames: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	report := result.Reports()[0]
	if report.Pass || result.Pass() {
		t.Fatalf("expected wrong clock domain to fail: %+v", report)
	}
	if math.Abs(report.DriftFrames) < 10 {
		t.Fatalf("expected a cumulative drift signature, got %+v", report)
	}
}

func TestBuildAlignmentSortsRecordsAndValidatesAssignment(t *testing.T) {
	reference := testReference()
	device := testDevices()["program-dac"]
	records := makeBusRecords(t, ProgramBus, device, reference, 2_000, 0, 1_000, 100)
	records[1], records[2] = records[2], records[1]

	result, err := BuildAlignment(records, AlignmentConfig{
		Reference:       reference,
		Devices:         testDevices(),
		BusDevices:      map[Bus]string{ProgramBus: device.ID},
		ToleranceFrames: 0.51,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Pass() {
		t.Fatalf("out-of-order return records should sort cleanly: %+v", result.Reports())
	}

	records[1].DeviceID = "monitor-dac"
	if _, err := BuildAlignment(records, AlignmentConfig{
		Reference:  reference,
		Devices:    testDevices(),
		BusDevices: map[Bus]string{ProgramBus: device.ID},
	}); err == nil {
		t.Fatal("expected a record from the wrong device to be rejected")
	}
}
