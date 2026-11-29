package output

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"

	"vfxpull/internal/pull"
)

func sampleReport(t *testing.T) pull.Report {
	t.Helper()
	key := int64(1012)
	report, err := pull.Generate(pull.Manifest{
		TimelineFPS: 24,
		Shots: []pull.Shot{{
			ID: "SH010",
			Source: pull.Source{
				File: "plate.mov", FPS: 24, StartFrame: 1001, FrameCount: 24,
			},
			Timeline: pull.Timeline{StartFrame: 1001, EndFrame: 1024},
			MustKeep: []pull.MustKeep{{SourceFrame: &key, Label: "impact"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func TestWriteCSVViews(t *testing.T) {
	report := sampleReport(t)
	tests := []struct {
		view      string
		header    string
		wantRows  int
		checkCell string
	}{
		{"timeline-csv", "timeline_frame", 24, "SH010"},
		{"pull-csv", "source_frame", 24, "plate.mov"},
		{"keys-csv", "nearest_source_frame", 1, "impact"},
	}

	for _, test := range tests {
		t.Run(test.view, func(t *testing.T) {
			var buffer bytes.Buffer
			if err := WriteCSV(&buffer, report, test.view); err != nil {
				t.Fatal(err)
			}
			rows, err := csv.NewReader(strings.NewReader(buffer.String())).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != test.wantRows+1 {
				t.Fatalf("rows = %d, want %d data rows plus header", len(rows), test.wantRows)
			}
			if rows[0][0] != test.header && !strings.Contains(strings.Join(rows[0], ","), test.header) {
				t.Fatalf("header %v does not contain %q", rows[0], test.header)
			}
			if !strings.Contains(strings.Join(rows[1], ","), test.checkCell) {
				t.Fatalf("first row %v does not contain %q", rows[1], test.checkCell)
			}
		})
	}
}

func TestWriteJSON(t *testing.T) {
	var buffer bytes.Buffer
	if err := WriteJSON(&buffer, sampleReport(t)); err != nil {
		t.Fatal(err)
	}
	text := buffer.String()
	for _, want := range []string{`"schema_version": 1`, `"shot_id": "SH010"`, `"equivalent": true`} {
		if !strings.Contains(text, want) {
			t.Fatalf("JSON does not contain %q", want)
		}
	}
}
