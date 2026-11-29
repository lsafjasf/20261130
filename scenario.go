package replaygate

import (
	"fmt"
	"strings"
)

// Operation is one step in a replay scenario. Range may be supplied either as
// a nested object or as top-level in/out fields.
type Operation struct {
	Op         string `json:"op"`
	EventID    string `json:"event_id"`
	Range      *Range `json:"range,omitempty"`
	In         *int64 `json:"in,omitempty"`
	Out        *int64 `json:"out,omitempty"`
	ClipID     string `json:"clip_id,omitempty"`
	OperatorID string `json:"operator_id,omitempty"`
	TriggerID  string `json:"trigger_id,omitempty"`
	ResponseID string `json:"response_id,omitempty"`
}

// Scenario is a replayable sequence of coordinator operations.
type Scenario struct {
	ToleranceFrames *int64      `json:"tolerance_frames,omitempty"`
	Operations      []Operation `json:"operations"`
}

// StepResult records the typed result of one operation.
type StepResult struct {
	Index     int            `json:"index"`
	Op        string         `json:"op"`
	Trigger   *TriggerResult `json:"trigger,omitempty"`
	Clip      *AcceptResult  `json:"clip,omitempty"`
	Selection *Selection     `json:"selection,omitempty"`
	Unlocked  *bool          `json:"unlocked,omitempty"`
}

// ScenarioResult contains every step plus the final applied state.
type ScenarioResult struct {
	Tolerance int64        `json:"tolerance_frames"`
	Steps     []StepResult `json:"steps"`
	Snapshot  Snapshot     `json:"snapshot"`
}

// RunScenario executes operations in order against a new gate. The first
// failing operation aborts the scenario and names its one-based index.
func RunScenario(scenario Scenario) (ScenarioResult, error) {
	tolerance := DefaultToleranceFrames
	if scenario.ToleranceFrames != nil {
		tolerance = *scenario.ToleranceFrames
	}
	gate, err := NewWithConfig(Config{Tolerance: tolerance})
	if err != nil {
		return ScenarioResult{}, err
	}

	result := ScenarioResult{
		Tolerance: tolerance,
		Steps:     make([]StepResult, 0, len(scenario.Operations)),
	}
	for i, operation := range scenario.Operations {
		step, err := runOperation(gate, i+1, operation)
		if err != nil {
			return result, fmt.Errorf("operation %d (%s): %w", i+1, operation.Op, err)
		}
		result.Steps = append(result.Steps, step)
	}
	result.Snapshot = gate.Snapshot()
	return result, nil
}

func runOperation(gate *Gate, index int, operation Operation) (StepResult, error) {
	step := StepResult{Index: index, Op: strings.ToLower(strings.TrimSpace(operation.Op))}
	switch step.Op {
	case "trigger":
		r, err := operation.resolveRange()
		if err != nil {
			return step, err
		}
		trigger, err := gate.Trigger(TriggerRequest{
			EventID:    operation.EventID,
			Range:      r,
			OperatorID: operation.OperatorID,
		})
		step.Trigger = &trigger
		return step, err
	case "clip", "response", "server":
		r, err := operation.resolveRange()
		if err != nil {
			return step, err
		}
		clip, err := gate.AcceptClip(ClipResponse{
			EventID:    operation.EventID,
			TriggerID:  operation.TriggerID,
			ResponseID: operation.ResponseID,
			ClipID:     operation.ClipID,
			Range:      r,
			OperatorID: operation.OperatorID,
		})
		step.Clip = &clip
		return step, err
	case "select", "lock":
		selection, err := gate.Select(operation.EventID, operation.ClipID, operation.OperatorID)
		step.Selection = &selection
		return step, err
	case "unlock", "release":
		err := gate.Unlock(operation.EventID, operation.OperatorID)
		unlocked := err == nil
		step.Unlocked = &unlocked
		return step, err
	default:
		return step, fmt.Errorf("unknown operation %q", operation.Op)
	}
}

func (operation Operation) resolveRange() (Range, error) {
	if operation.Range != nil {
		return *operation.Range, operation.Range.Validate()
	}
	if operation.In == nil || operation.Out == nil {
		return Range{}, fmt.Errorf("%w: operation needs range or in/out", ErrInvalidRange)
	}
	r := Range{In: *operation.In, Out: *operation.Out}
	return r, r.Validate()
}
