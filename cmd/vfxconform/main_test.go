package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exampleManifest = "../../examples/shot-flattened.json"

func TestRunTextReport(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", exampleManifest, "-format", "text"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "precomp -> flatten") || !strings.Contains(out, "保留路径") {
		t.Fatalf("unexpected report:\n%s", out)
	}
}

func TestRunJSONReport(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", exampleManifest}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if _, ok := doc["earliest_irreversible_merge"]; !ok {
		t.Fatal("JSON report has no earliest_irreversible_merge")
	}
}

func TestRunFailOnLoss(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", exampleManifest, "-fail-on-loss"}, strings.NewReader(""), &stdout, &stderr)
	if code != 2 {
		t.Fatalf("exit = %d, want 2; stderr = %s", code, stderr.String())
	}
}

func TestRunRejectsUnknownFormat(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", exampleManifest, "-format", "yaml"}, strings.NewReader(""), &stdout, &stderr)
	if code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
}

func TestRunStdinAndFileOutput(t *testing.T) {
	data, err := os.ReadFile(exampleManifest)
	if err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(t.TempDir(), "report.json")
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", "-", "-out", outPath}, bytes.NewReader(data), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, stderr.String())
	}
	written, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(written, []byte("earliest_irreversible_merge")) {
		t.Fatalf("file output missing merge finding:\n%s", written)
	}
}
