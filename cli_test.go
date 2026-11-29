package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"transitionguard/internal/engine"
)

func runWithScenario(t *testing.T, scenario string, extraArgs ...string) (int, string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "scenario.json")
	if err := os.WriteFile(path, []byte(scenario), 0o600); err != nil {
		t.Fatal(err)
	}
	args := append([]string{"-in", path, "-out", "-"}, extraArgs...)
	var stdout, stderr bytes.Buffer
	code := runCLI(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestCLIJSONReportKeepsSecondTrigger(t *testing.T) {
	scenario := `{
	  "name": "two triggers",
	  "fps": 25,
	  "program": "cam1",
	  "preview": "cam2",
	  "sources": [{"id":"cam1"},{"id":"cam2"}],
	  "frames": [{
	    "buttons": [
	      {"button":"program_transition","request":{"id":"a","kind":"mix","duration_frames":4}},
	      {"button":"preview_transition","request":{"id":"b","kind":"mix","duration_frames":4}}
	    ]
	  }]
	}`
	code, stdout, stderr := runWithScenario(t, scenario, "-format", "json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var report engine.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if report.Summary.Completed != 2 || report.Summary.BlackFrames != 0 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	if report.Summary.QueuedConflicts != 1 {
		t.Fatalf("conflicts = %d, want 1", report.Summary.QueuedConflicts)
	}
	if len(report.Frames) != 8 {
		t.Fatalf("frames = %d, want 8", len(report.Frames))
	}
	first := report.Frames[0]
	if !first.Buttons[string(engine.ButtonProgramTransition)] ||
		!first.Buttons[string(engine.ButtonPreviewTransition)] {
		t.Fatalf("frame zero buttons = %+v", first.Buttons)
	}
	if len(first.ButtonEvents) != 2 {
		t.Fatalf("frame zero button events = %+v", first.ButtonEvents)
	}
	if len(report.Requests) != 2 || report.Requests[1].Status != engine.StatusCompleted {
		t.Fatalf("requests = %+v", report.Requests)
	}
}

func TestCLITextDemoShowsBothBusButtons(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := runCLI(nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	text := stdout.String()
	for _, needle := range []string{
		"program_transition+preview_transition",
		"conflict=pvw-take/queued",
		"black_frames=0",
		"completed=2",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("demo output missing %q:\n%s", needle, text)
		}
	}
}

func TestCLICancelQueuedRequest(t *testing.T) {
	scenario := `{
	  "program": "cam1",
	  "preview": "cam2",
	  "frames": [
	    {"buttons": [
	      {"button":"program_transition","request":{"id":"a","kind":"mix","duration_frames":6}},
	      {"button":"preview_transition","request":{"id":"b","kind":"mix","duration_frames":6}}
	    ]},
	    {},
	    {"buttons": [{"button":"cancel","cancel_id":"b","reason":"preview abort"}]}
	  ]
	}`
	code, stdout, stderr := runWithScenario(t, scenario, "-format", "json")
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr)
	}
	var report engine.Report
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if report.Summary.Completed != 1 || report.Summary.Cancelled != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	if report.Summary.BlackFrames != 0 {
		t.Fatalf("black frames = %d", report.Summary.BlackFrames)
	}
	if !report.Frames[2].Buttons[string(engine.ButtonCancel)] {
		t.Fatalf("cancel button missing at frame 2: %+v", report.Frames[2].Buttons)
	}
	if report.Requests[1].StartedFrame != nil {
		t.Fatalf("cancelled request started: %+v", report.Requests[1])
	}
}

func TestCLIRejectsMismatchedButtonAndBus(t *testing.T) {
	scenario := `{
	  "program": "cam1",
	  "preview": "cam2",
	  "frames": [{
	    "buttons": [
	      {"button":"program_transition","request":{"id":"a","bus":"preview","kind":"mix","duration_frames":2}}
	    ]
	  }]
	}`
	code, _, stderr := runWithScenario(t, scenario, "-format", "json")
	if code != 2 {
		t.Fatalf("exit = %d, want 2; stderr = %s", code, stderr)
	}
	if !strings.Contains(stderr, "does not match request bus") {
		t.Fatalf("stderr = %s", stderr)
	}
}
