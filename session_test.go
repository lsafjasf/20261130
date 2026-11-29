package audiobus

import (
	"math"
	"testing"
)

func newThreeBusSession(t *testing.T) *Session {
	t.Helper()
	devices := testDevices()
	session, err := NewSession(testReference(), devices, map[Bus]string{
		ProgramBus: "program-dac",
		MonitorBus: "monitor-dac",
		RecordBus:  "record-adc",
	})
	if err != nil {
		t.Fatal(err)
	}
	anchors := []BufferRecord{
		{Bus: ProgramBus, DeviceID: "program-dac", ReferenceFrame: 1_000, DeviceFrame: 480_000},
		{Bus: MonitorBus, DeviceID: "monitor-dac", ReferenceFrame: 1_000, DeviceFrame: 479_963},
		{Bus: RecordBus, DeviceID: "record-adc", ReferenceFrame: 1_000, DeviceFrame: 480_053},
	}
	if err := session.Start(anchors, 1_000); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestSessionPauseResumeKeepsExactPlayhead(t *testing.T) {
	session := newThreeBusSession(t)
	if err := session.Advance(48_000); err != nil {
		t.Fatal(err)
	}
	if err := session.Pause(); err != nil {
		t.Fatal(err)
	}
	pausedAt := session.Playhead()
	if err := session.Advance(128); err == nil {
		t.Fatal("advance should fail while paused")
	}
	if session.Playhead().Cmp(pausedAt) != 0 {
		t.Fatal("pause moved the playhead")
	}

	reference := testReference()
	devices := testDevices()
	var anchors []BufferRecord
	for bus, deviceID := range map[Bus]string{
		ProgramBus: "program-dac",
		MonitorBus: "monitor-dac",
		RecordBus:  "record-adc",
	} {
		relation, err := NewRelation(devices[deviceID], reference, 0, 0)
		if err != nil {
			t.Fatal(err)
		}
		deviceFrame := roundRat(relation.DeviceFrame(pausedAt))
		deviceFrame += roundRat(ratMul(ratFromInt64(24_000), relation.FramesPerReference()))
		anchors = append(anchors, BufferRecord{
			Bus:            bus,
			DeviceID:       deviceID,
			ReferenceFrame: 49_000,
			DeviceFrame:    deviceFrame,
		})
	}
	if err := session.Resume(anchors); err != nil {
		t.Fatal(err)
	}
	if session.Playhead().Cmp(pausedAt) != 0 {
		t.Fatal("resume introduced a timeline gap")
	}
	for _, bus := range []Bus{ProgramBus, MonitorBus, RecordBus} {
		deviceFrame, err := session.DeviceFrame(bus)
		if err != nil {
			t.Fatal(err)
		}
		canonical, err := session.CanonicalFrame(bus, deviceFrame)
		if err != nil {
			t.Fatal(err)
		}
		if canonical.Cmp(pausedAt) != 0 {
			t.Fatalf("%s resumed at %s, want %s", bus, canonical.RatString(), pausedAt.RatString())
		}
	}

	events := session.Events()
	if len(events) != 3 || events[2].Kind != ResumeTransition {
		t.Fatalf("unexpected transition log: %+v", events)
	}
	if math.Abs(events[2].SeamErrorFrames) > 1e-12 {
		t.Fatalf("resume seam is not zero: %+v", events[2])
	}
}

func TestSessionSwitchReplacesClockRelationAtSamePlayhead(t *testing.T) {
	session := newThreeBusSession(t)
	if err := session.Advance(96_000); err != nil {
		t.Fatal(err)
	}
	playhead := session.Playhead()
	oldFrame, err := session.DeviceFrame(MonitorBus)
	if err != nil {
		t.Fatal(err)
	}

	record := BufferRecord{
		Bus:            MonitorBus,
		DeviceID:       "monitor-b",
		ReferenceFrame: 97_000,
		DeviceFrame:    3_200_017,
	}
	if err := session.Switch(record); err != nil {
		t.Fatal(err)
	}
	if session.Playhead().Cmp(playhead) != 0 {
		t.Fatal("switch moved the playhead")
	}
	device, _ := session.DeviceForBus(MonitorBus)
	if device != "monitor-b" {
		t.Fatalf("monitor bus still uses %s", device)
	}
	newFrame, err := session.DeviceFrame(MonitorBus)
	if err != nil {
		t.Fatal(err)
	}
	if newFrame.Cmp(oldFrame) == 0 {
		t.Fatal("switch did not adopt the new device clock frame")
	}
	canonical, err := session.CanonicalFrame(MonitorBus, newFrame)
	if err != nil {
		t.Fatal(err)
	}
	if canonical.Cmp(playhead) != 0 {
		t.Fatalf("switch seam: got %s, want %s", canonical.RatString(), playhead.RatString())
	}
	events := session.Events()
	if last := events[len(events)-1]; last.Kind != SwitchTransition || math.Abs(last.SeamErrorFrames) > 1e-12 {
		t.Fatalf("unexpected switch transition: %+v", last)
	}
}

func TestSessionRejectsSwitchAtWrongPlayhead(t *testing.T) {
	session := newThreeBusSession(t)
	err := session.Switch(BufferRecord{
		Bus:            ProgramBus,
		DeviceID:       "program-dac",
		ReferenceFrame: 999,
		DeviceFrame:    1,
	})
	if err == nil {
		t.Fatal("expected stale switch record to be rejected")
	}
}
