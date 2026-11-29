package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const parallelConfig = `{
	"nodes": [
		{"id": "vocal", "kind": "source"},
		{"id": "bus", "kind": "bus"},
		{"id": "compressor", "kind": "compressor"},
		{"id": "master", "kind": "output"}
	],
	"sends": [
		{"from": "vocal", "to": "bus"},
		{"from": "bus", "to": "compressor"},
		{"from": "compressor", "to": "master"},
		{"from": "bus", "to": "master"}
	]
}`

func TestRunRendersCompletePathsBeforeExecution(t *testing.T) {
	var stdout, stderr strings.Builder
	code := run([]string{"-execute"}, strings.NewReader(parallelConfig), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run() = %d, stderr = %q", code, stderr.String())
	}

	output := stdout.String()
	for _, path := range []string{
		"vocal -> bus -> compressor -> master",
		"vocal -> bus -> master",
	} {
		pathIndex := strings.Index(output, path)
		executeIndex := strings.Index(output, "Executing:")
		if pathIndex < 0 {
			t.Fatalf("output missing path %q:\n%s", path, output)
		}
		if executeIndex < 0 || pathIndex > executeIndex {
			t.Fatalf("path %q was not rendered before execution:\n%s", path, output)
		}
	}
	if !strings.Contains(output, "01. vocal -> bus") ||
		!strings.Contains(output, "04. bus -> master") {
		t.Fatalf("sends were not rendered in declaration order:\n%s", output)
	}
}

func TestRunReadsFileAndBlocksFeedbackLoop(t *testing.T) {
	config := `{
		"nodes": [
			{"id": "source", "kind": "source"},
			{"id": "a", "kind": "effect"},
			{"id": "b", "kind": "effect"},
			{"id": "master", "kind": "output"}
		],
		"sends": [
			{"from": "source", "to": "a"},
			{"from": "a", "to": "b"},
			{"from": "b", "to": "a"},
			{"from": "a", "to": "master"}
		]
	}`
	path := filepath.Join(t.TempDir(), "routing.json")
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	var stdout, stderr strings.Builder
	code := run([]string{"-execute", path}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("run() = %d, want 1; stdout = %q, stderr = %q", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "a -> b -> a") {
		t.Fatalf("stdout missing feedback loop:\n%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "feedback loop detected") {
		t.Fatalf("stderr missing blocking error: %q", stderr.String())
	}
	if strings.Contains(stdout.String(), "apply ") {
		t.Fatalf("sends were applied despite feedback loop:\n%s", stdout.String())
	}
}
