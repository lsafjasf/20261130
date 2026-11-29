package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lsafjasf/20261130"
)

func TestRunWritesScopedPlan(t *testing.T) {
	input := `{
		"cdls": [{
			"id": "scene-1",
			"scopes": [{"scene": "S01", "sourceId": "CAM_A"}]
		}],
		"shots": [{"id": "clip-001", "scene": "S01", "sourceId": "CAM_A"}]
	}`
	var output bytes.Buffer

	err := run([]string{"-in", "-", "-out", "-"}, strings.NewReader(input), &output)
	if err != nil {
		t.Fatalf("run() error = %v", err)
	}
	var plan cdlscope.Plan
	if err := json.Unmarshal(output.Bytes(), &plan); err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if len(plan.Assignments) != 1 || plan.Assignments[0].CDLID != "scene-1" {
		t.Fatalf("plan = %+v", plan)
	}
}

func TestRunFailsWithoutApplyingGlobalDefault(t *testing.T) {
	input := `{
		"cdls": [{
			"id": "scene-1",
			"scopes": [{"scene": "S01", "sourceId": "CAM_A"}]
		}],
		"shots": [{"id": "clip-001", "scene": "S01"}]
	}`
	var output bytes.Buffer

	err := run([]string{"-in", "-", "-out", "-"}, strings.NewReader(input), &output)
	if err == nil {
		t.Fatal("run() error = nil, want ungraded shot failure")
	}
	var plan cdlscope.Plan
	if decodeErr := json.Unmarshal(output.Bytes(), &plan); decodeErr != nil {
		t.Fatalf("decode output: %v", decodeErr)
	}
	if len(plan.Assignments) != 0 {
		t.Fatalf("assignments = %+v, want none", plan.Assignments)
	}
	if len(plan.Unmatched) != 1 || plan.Unmatched[0].Code != "missing_source_id" {
		t.Fatalf("unmatched = %+v", plan.Unmatched)
	}
}
