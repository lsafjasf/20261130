package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"fanreducer/internal/fan"
)

func TestRunJSONAndText(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fan.wav")
	if err := os.WriteFile(path, testWAV(16000, 2.5), 0o600); err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-in", path, "-format", "json", "-blades", "7"}, &stdout, &stderr); err != nil {
		t.Fatalf("run: %v\n%s", err, stderr.String())
	}
	if bytes.Contains(stdout.Bytes(), []byte(`"sentences": null`)) {
		t.Fatalf("sentences must be an array:\n%s", stdout.String())
	}
	var report fan.Report
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("decode report: %v\n%s", err, stdout.String())
	}
	if report.SampleRate != 16000 || math.Abs(report.DurationS-2.5) > 0.01 {
		t.Fatalf("unexpected report header: %+v", report)
	}
	if len(report.Suggestions) == 0 || report.Suggestions[0].StartSample != 0 {
		t.Fatalf("unexpected suggestions: %+v", report.Suggestions)
	}

	stdout.Reset()
	stderr.Reset()
	if err := run([]string{"-in", path, "-format", "text"}, &stdout, &stderr); err != nil {
		t.Fatalf("text run: %v\n%s", err, stderr.String())
	}
	if !strings.Contains(stdout.String(), "分段建议") || !strings.Contains(stdout.String(), "风扇") {
		t.Fatalf("unexpected text report:\n%s", stdout.String())
	}
}

func testWAV(sampleRate int, seconds float64) []byte {
	frames := int(float64(sampleRate) * seconds)
	data := make([]byte, frames*2)
	for i := 0; i < frames; i++ {
		t := float64(i) / float64(sampleRate)
		f0 := 158 + 5*math.Sin(2*math.Pi*t/3)
		sample := 0.02 * math.Sin(2*math.Pi*f0*t)
		sample += 0.008 * math.Sin(2*math.Pi*2*f0*t)
		binary.LittleEndian.PutUint16(data[i*2:], uint16(int16(sample*32767)))
	}
	const fmtSize = 16
	total := 4 + 8 + fmtSize + 8 + len(data)
	out := make([]byte, 0, total+8)
	out = append(out, "RIFF"...)
	out = appendLE32(out, uint32(total))
	out = append(out, "WAVEfmt "...)
	out = appendLE32(out, fmtSize)
	fmtChunk := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtChunk[0:2], 1)
	binary.LittleEndian.PutUint16(fmtChunk[2:4], 1)
	binary.LittleEndian.PutUint32(fmtChunk[4:8], uint32(sampleRate))
	binary.LittleEndian.PutUint32(fmtChunk[8:12], uint32(sampleRate*2))
	binary.LittleEndian.PutUint16(fmtChunk[12:14], 2)
	binary.LittleEndian.PutUint16(fmtChunk[14:16], 16)
	out = append(out, fmtChunk...)
	out = append(out, "data"...)
	out = appendLE32(out, uint32(len(data)))
	out = append(out, data...)
	return out
}

func appendLE32(dst []byte, value uint32) []byte {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return append(dst, raw[:]...)
}
