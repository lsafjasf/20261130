package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/lsafjasf/20261130/mhl"
)

func TestRunRetryConvergesAndWritesDeterministicReport(t *testing.T) {
	base := t.TempDir()
	manifestPath := filepath.Join(base, "card.mhl")
	copyRoot := filepath.Join(base, "copy")
	outputPath := filepath.Join(copyRoot, "report.json")
	if err := os.MkdirAll(copyRoot, 0o755); err != nil {
		t.Fatal(err)
	}

	sum := sha256.Sum256([]byte("media"))
	document := fmt.Sprintf(
		`<hashlist version="2.0"><hashes><hash><path size="5">clip.mov</path><sha256>%s</sha256></hash></hashes></hashlist>`,
		hex.EncodeToString(sum[:]),
	)
	if err := os.WriteFile(manifestPath, []byte(document), 0o644); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	args := []string{"-json", "-output", outputPath, manifestPath, copyRoot}
	if code := run(context.Background(), args, &stdout, &stderr); code != 1 {
		t.Fatalf("first exit = %d, stderr = %s", code, stderr.String())
	}
	var failedReport mhl.Report
	if err := json.Unmarshal(stdout.Bytes(), &failedReport); err != nil {
		t.Fatalf("decode report: %v", err)
	}
	if failedReport.OK || failedReport.Summary.Missing != 1 {
		t.Fatalf("first report = %#v", failedReport)
	}
	firstOutput := append([]byte(nil), stdout.Bytes()...)
	firstFile, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(firstOutput, firstFile) {
		t.Fatal("stdout JSON differs from atomic report")
	}

	if err := os.WriteFile(filepath.Join(copyRoot, "clip.mov"), []byte("media"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("second exit = %d, stderr = %s", code, stderr.String())
	}
	var successReport mhl.Report
	if err := json.Unmarshal(stdout.Bytes(), &successReport); err != nil {
		t.Fatalf("decode second report: %v", err)
	}
	if !successReport.OK || successReport.Summary.Verified != 1 {
		t.Fatalf("second report = %#v", successReport)
	}
	secondOutput := append([]byte(nil), stdout.Bytes()...)

	stdout.Reset()
	stderr.Reset()
	if code := run(context.Background(), args, &stdout, &stderr); code != 0 {
		t.Fatalf("third exit = %d, stderr = %s", code, stderr.String())
	}
	if !bytes.Equal(secondOutput, stdout.Bytes()) {
		t.Fatal("repeated verification produced different JSON")
	}
}

func TestRunUsageError(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), nil, &stdout, &stderr); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}
