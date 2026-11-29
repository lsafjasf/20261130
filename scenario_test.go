package replaygate

import (
	"strings"
	"testing"
)

func TestScenarioTripleTriggerThenManualSelection(t *testing.T) {
	tolerance := int64(2)
	scenario := Scenario{
		ToleranceFrames: &tolerance,
		Operations: []Operation{
			{Op: "trigger", EventID: "goal", Range: &Range{100, 120}},
			{Op: "trigger", EventID: "goal", Range: &Range{101, 120}},
			{Op: "trigger", EventID: "goal", Range: &Range{100, 119}},
			{Op: "response", EventID: "goal", ClipID: "a", Range: &Range{101, 120}},
			{Op: "response", EventID: "goal", ClipID: "b", Range: &Range{100, 120}},
			{Op: "select", EventID: "goal", ClipID: "a", OperatorID: "director"},
			{Op: "response", EventID: "goal", ClipID: "late", Range: &Range{100, 120}},
			{Op: "release", EventID: "goal", OperatorID: "director"},
		},
	}
	result, err := RunScenario(scenario)
	if err != nil {
		t.Fatalf("RunScenario: %v", err)
	}
	if len(result.Steps) != len(scenario.Operations) {
		t.Fatalf("steps = %d, want %d", len(result.Steps), len(scenario.Operations))
	}
	if !result.Steps[0].Trigger.Dispatch || result.Steps[1].Trigger.Dispatch || result.Steps[2].Trigger.Dispatch {
		t.Fatalf("unexpected trigger dispatch decisions: %+v", result.Steps[:3])
	}
	if !result.Steps[6].Clip.Locked {
		t.Fatalf("late response was not locked: %+v", result.Steps[6].Clip)
	}
	if len(result.Snapshot.Events) != 1 {
		t.Fatalf("events = %d, want 1", len(result.Snapshot.Events))
	}
	event := result.Snapshot.Events[0]
	if event.PreparedClipID != "b" || event.Locked || len(event.LateResponses) != 1 {
		t.Fatalf("final event = %+v", event)
	}
}

func TestScenarioReportsFailingOperation(t *testing.T) {
	scenario := Scenario{Operations: []Operation{{Op: "trigger", EventID: "goal"}}}
	_, err := RunScenario(scenario)
	if err == nil || !strings.Contains(err.Error(), "operation 1 (trigger)") {
		t.Fatalf("err = %v", err)
	}
}
