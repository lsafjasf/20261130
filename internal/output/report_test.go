package output

import (
	"bytes"
	"strings"
	"testing"

	"shadetrack/internal/model"
)

func sampleResult() *model.SolveResult {
	return &model.SolveResult{
		Cameras:     []string{"cam0", "cam1"},
		Times:       []float64{0, 100},
		Config:      model.DefaultConfig(),
		AnchorCount: map[string]int{"gray": 4, "skin": 2, "overlap": 2},
		Connected:   true,
		Residuals: []model.Residual{
			{Kind: "gray", Count: 4, RMSStops: 0.02},
			{Kind: "skin", Count: 2, RMSStops: 0.05},
			{Kind: "overlap", Count: 2, RMSStops: 0.04},
		},
		Timeline: []model.NodeState{
			{Time: 0, Camera: "cam0", AEStops: 0, AWBRedX: 0, AWBBlueX: 0, Confidence: 1},
			{Time: 0, Camera: "cam1", AEStops: 0, AWBRedX: 0, AWBBlueX: 0, Confidence: 1},
			{Time: 100, Camera: "cam0", AEStops: 0.1, AWBRedX: 0.02, AWBBlueX: -0.01, Confidence: 0.8},
			{Time: 100, Camera: "cam1", AEStops: -0.08, AWBRedX: -0.03, AWBBlueX: 0.02, Confidence: 0.7},
		},
		Corrections: []model.Correction{
			{Time: 0, Camera: "cam0", MultR: 1, MultG: 1, MultB: 1, KneeStart: 0.85},
			{Time: 0, Camera: "cam1", MultR: 1, MultG: 1, MultB: 1, KneeStart: 0.85},
			{Time: 100, Camera: "cam0", MultR: 0.93, MultG: 0.95, MultB: 1.01, KneeStart: 0.85},
			{Time: 100, Camera: "cam1", MultR: 1.06, MultG: 1.04, MultB: 0.97, KneeStart: 0.85},
		},
	}
}

func TestWriteReport(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteReport(&buf, sampleResult()); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	if strings.Count(html, "<svg ") != 3 {
		t.Fatalf("expected 3 charts, got %d", strings.Count(html, "<svg "))
	}
	if !strings.Contains(html, "cam0") || !strings.Contains(html, "相机图连通") {
		t.Fatal("report missing camera labels or connectivity badge")
	}
}

func TestWriteTimelineCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteTimelineCSV(&buf, sampleResult()); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 5 { // header + 4 rows
		t.Fatalf("expected 5 CSV lines, got %d", len(lines))
	}
	if !strings.HasPrefix(lines[0], "time_s,camera") {
		t.Fatal("unexpected CSV header")
	}
}

func TestWriteCorrectionsJSON(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteCorrectionsJSON(&buf, sampleResult()); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "linear scene light") || !strings.Contains(text, "\"multR\"") {
		t.Fatal("corrections JSON missing contract fields")
	}
}
