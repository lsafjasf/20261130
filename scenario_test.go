package audiobus

import (
	"math"
	"testing"
)

func TestRunScenarioAcrossStartPauseAndSwitch(t *testing.T) {
	switchAnchor := int64(1_234_567)
	scenario := Scenario{
		Name:      "three-bus-transitions",
		Reference: testReference(),
		Devices: []Domain{
			testDevices()["program-dac"],
			testDevices()["monitor-dac"],
			testDevices()["record-adc"],
			testDevices()["monitor-b"],
		},
		Buses: map[Bus]string{
			ProgramBus: "program-dac",
			MonitorBus: "monitor-dac",
			RecordBus:  "record-adc",
		},
		BufferFrames:    128,
		DurationFrames:  48_000 * 120,
		ToleranceFrames: 0.51,
		Events: []ScenarioEvent{
			{AtFrame: 1_920_000, Kind: "pause"},
			{AtFrame: 1_920_000, Kind: "resume", PauseGapFrames: 24_000},
			{AtFrame: 4_800_000, Kind: "switch", Bus: MonitorBus, Device: "monitor-b", AnchorDeviceFrame: &switchAnchor},
		},
	}

	report, err := RunScenario(scenario)
	if err != nil {
		t.Fatal(err)
	}
	if !report.Pass || report.Status != "pass" {
		t.Fatalf("scenario failed: %+v", report)
	}
	if report.MaxAlignmentErrorFrames > 0.51 {
		t.Fatalf("alignment error too large: %+v", report)
	}
	if report.MaxCumulativeDriftFrames > 0.05 {
		t.Fatalf("cumulative drift detected: %+v", report)
	}
	if math.Abs(report.MaxTransitionSeamFrames) > 1e-12 {
		t.Fatalf("transition seam detected: %+v", report)
	}
	if len(report.Transitions) != 4 {
		t.Fatalf("expected start/pause/resume/switch transitions, got %+v", report.Transitions)
	}

	monitorSegments := 0
	for _, segment := range report.BusSegments {
		if segment.Bus == MonitorBus {
			monitorSegments++
		}
		if !segment.Pass {
			t.Fatalf("bus segment failed: %+v", segment)
		}
	}
	if monitorSegments != 3 {
		t.Fatalf("monitor should have initial, resumed, and switched segments; got %d", monitorSegments)
	}
}

func TestRunScenarioRejectsUnreachableResume(t *testing.T) {
	scenario := Scenario{
		Name:            "bad-resume",
		Reference:       testReference(),
		Devices:         []Domain{testDevices()["program-dac"]},
		Buses:           map[Bus]string{ProgramBus: "program-dac"},
		BufferFrames:    128,
		DurationFrames:  1_000,
		ToleranceFrames: 1,
		Events: []ScenarioEvent{
			{AtFrame: 128, Kind: "pause"},
			{AtFrame: 256, Kind: "resume"},
		},
	}
	if _, err := RunScenario(scenario); err == nil {
		t.Fatal("expected a paused playhead to remain at the same canonical frame")
	}
}
