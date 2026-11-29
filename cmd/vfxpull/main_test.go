package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

const stdinManifest = `{
  "timeline_fps": 24,
  "shots": [{
    "id": "SH010",
    "source": {"file": "plate.mov", "fps": 120, "start_frame": 1001, "frame_count": 120},
    "timeline": {"start_frame": 1001, "end_frame": 1024},
    "must_keep": [{"source_frame": 1002, "label": "impact"}]
  }]
}`

func TestRunJSONFromStdin(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", "-"}, strings.NewReader(stdinManifest), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	var document map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("stdout is not JSON: %v\n%s", err, stdout.String())
	}
	if document["timeline_fps"].(float64) != 24 {
		t.Fatalf("unexpected timeline_fps: %v", document["timeline_fps"])
	}
	if !strings.Contains(stderr.String(), "SOURCE_WINDOW_COLLAPSE") ||
		!strings.Contains(stderr.String(), "KEY_ACTION_NOT_ON_TIMELINE") {
		t.Fatalf("expected mapping warnings, got %q", stderr.String())
	}
}

func TestRunCSVAndBadArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run(
		[]string{"-input", "-", "-format", "pull-csv"},
		strings.NewReader(stdinManifest), &stdout, &stderr,
	)
	if code != 0 {
		t.Fatalf("exit code = %d, stderr = %s", code, stderr.String())
	}
	if !strings.HasPrefix(stdout.String(), "shot_id,source_file") {
		t.Fatalf("unexpected CSV header: %q", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run(
		[]string{"-input", "-", "-format", "keys"},
		strings.NewReader(stdinManifest), &stdout, &stderr,
	)
	if code != 0 || !strings.Contains(stdout.String(), "selection_status") {
		t.Fatalf("format alias failed: code = %d, stdout = %q", code, stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-input", "-", "-format", "xlsx"}, strings.NewReader(stdinManifest), &stdout, &stderr)
	if code != 2 || !strings.Contains(stderr.String(), "unknown format") {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
}

func TestRunRejectsUnknownFieldInStrictMode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	input := strings.Replace(stdinManifest, `"timeline_fps": 24`, `"timeline_fps": 24, "typo": true`, 1)
	code := run([]string{"-input", "-", "-strict"}, strings.NewReader(input), &stdout, &stderr)
	if code != 1 || !strings.Contains(stderr.String(), "unknown field") {
		t.Fatalf("exit code = %d, stderr = %q", code, stderr.String())
	}
}
