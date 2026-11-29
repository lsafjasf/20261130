package adr

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"
)

func TestSampleProject(t *testing.T) {
	project, err := LoadProject("../../testdata/project.json")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Analyze(project)
	if err != nil {
		t.Fatal(err)
	}
	wantSummary := Summary{Total: 6, Dub: 1, Rewrite: 3, Delete: 2}
	if report.Summary != wantSummary {
		t.Errorf("summary = %+v, want %+v", report.Summary, wantSummary)
	}
	wantStatus := map[string]Status{
		"ADR-001": StatusDub,
		"ADR-002": StatusRewrite,
		"ADR-003": StatusDelete,
		"ADR-004": StatusDelete,
		"ADR-005": StatusRewrite,
		"ADR-006": StatusRewrite,
	}
	byID := cueMap(report)
	for id, want := range wantStatus {
		if got := byID[id].Status; got != want {
			t.Errorf("%s status = %s, want %s", id, got, want)
		}
	}
	assertFinding(t, byID["ADR-002"], "source_trimmed")
	assertFinding(t, byID["ADR-002"], "number_changed")
	assertFinding(t, byID["ADR-003"], "dialogue_replaced")
	assertFinding(t, byID["ADR-004"], "shot_missing")
	assertFinding(t, byID["ADR-005"], "lip_mismatch")
	assertFinding(t, byID["ADR-006"], "shot_retimed")
	assertFinding(t, byID["ADR-006"], "source_changed")

	if got := byID["ADR-002"].Source.AlignedRange.Frames; got != 30 {
		t.Errorf("ADR-002 aligned frames = %d, want 30", got)
	}
	if got := byID["ADR-002"].Source.RetainedRatio; math.Abs(got-0.6) > 1e-9 {
		t.Errorf("ADR-002 retained ratio = %v, want 0.6", got)
	}
	if got := byID["ADR-006"].Source.Scale; math.Abs(got-0.4) > 1e-9 {
		t.Errorf("ADR-006 scale = %v, want 0.4", got)
	}
	if got := byID["ADR-006"].Source.AlignedRange.Frames; got != 16 {
		t.Errorf("ADR-006 aligned frames = %d, want 16", got)
	}
	if got := byID["ADR-005"].Lip.Coverage; got == nil || math.Abs(*got-0.5) > 1e-9 {
		t.Errorf("ADR-005 lip coverage = %v, want 0.5", got)
	}
	for _, id := range []string{"ADR-003", "ADR-004"} {
		if byID[id].SuggestedRange != nil || byID[id].SuggestedText != "" {
			t.Errorf("%s delete result should not suggest a replacement cue", id)
		}
	}
	for i := range report.Cues {
		assertFindingSeverity(t, &report.Cues[i])
	}
}

func TestLineAndLipEdgeCases(t *testing.T) {
	baseCue := Cue{
		ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "A1",
		Line:        "We have to move now.",
		SourceRange: Range{Start: "10", End: "50"},
		LipRange:    &Range{Start: "12", End: "48"},
	}
	baseShot := Shot{
		ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
		SourceRange: Range{Start: "0", End: "100"},
	}
	cases := []struct {
		name       string
		cue        Cue
		current    Shot
		wantStatus Status
		wantCode   string
	}{
		{
			name: "character line removed",
			cue:  baseCue,
			current: Shot{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
				SourceRange: Range{Start: "0", End: "100"},
				Lines: []Line{{Character: "BOB", Text: "We have to move now.",
					LipRange: &Range{Start: "12", End: "48"}}},
			},
			wantStatus: StatusDelete,
			wantCode:   "character_line_missing",
		},
		{
			name: "current line data missing",
			cue:  baseCue,
			current: Shot{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
				SourceRange: Range{Start: "0", End: "100"},
			},
			wantStatus: StatusRewrite,
			wantCode:   "current_line_data_missing",
		},
		{
			name: "lip data missing",
			cue:  baseCue,
			current: Shot{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
				SourceRange: Range{Start: "0", End: "100"},
				Lines:       []Line{{Character: "MARA", Text: "We have to move now."}},
			},
			wantStatus: StatusRewrite,
			wantCode:   "lip_data_missing",
		},
		{
			name: "source mostly removed",
			cue: Cue{
				ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "A1",
				Line:        "We have to move now.",
				SourceRange: Range{Start: "0", End: "100"},
				LipRange:    &Range{Start: "10", End: "90"},
			},
			current: Shot{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
				SourceRange: Range{Start: "90", End: "200"},
				Lines: []Line{{Character: "MARA", Text: "We have to move now.",
					LipRange: &Range{Start: "100", End: "190"}}},
			},
			wantStatus: StatusDelete,
			wantCode:   "source_mostly_removed",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &Project{
				FPS: "24",
				Old: OldScript{
					Shots: []Shot{baseShot},
					Cues:  []Cue{tc.cue},
				},
				Current: CurrentCut{Shots: []Shot{tc.current}},
			}
			report, err := Analyze(p)
			if err != nil {
				t.Fatal(err)
			}
			got := report.Cues[0]
			if got.Status != tc.wantStatus {
				t.Errorf("status = %s, want %s; findings=%+v", got.Status, tc.wantStatus, got.Findings)
			}
			assertFinding(t, &got, tc.wantCode)
		})
	}
}

func TestSameDurationDifferentTakeStillDubs(t *testing.T) {
	p := &Project{
		FPS: "24",
		Old: OldScript{
			Shots: []Shot{{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "OLD",
				SourceRange: Range{Start: "0", End: "100"},
			}},
			Cues: []Cue{{
				ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "OLD",
				Line:        "We have to move now.",
				SourceRange: Range{Start: "20", End: "60"},
				LipRange:    &Range{Start: "22", End: "58"},
			}},
		},
		Current: CurrentCut{Shots: []Shot{{
			ID: "SH1", Scene: "S1", Shot: "1", SourceID: "NEW",
			SourceRange: Range{Start: "200", End: "300"},
			Lines: []Line{{Character: "MARA", Text: "We have to move now.",
				LipRange: &Range{Start: "222", End: "258"}}},
		}}},
	}
	report, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	got := report.Cues[0]
	if got.Status != StatusDub {
		t.Errorf("status = %s, want dub; findings=%+v", got.Status, got.Findings)
	}
	if got.Source.AlignedRange.StartFrame != 220 || got.Source.AlignedRange.EndFrame != 260 {
		t.Errorf("mapped range = %+v, want 220..260", got.Source.AlignedRange)
	}
	assertFinding(t, &got, "source_changed")
}

func TestSourceMapping(t *testing.T) {
	m := sourceMapping{
		oldRef: Span{Start: 0, End: 100},
		newRef: Span{Start: 200, End: 250},
		scale:  0.5,
		method: "shot_relative",
	}
	if got := m.mapFrame(20); got != 210 {
		t.Errorf("mapFrame(20) = %d, want 210", got)
	}
	if got := m.mapFrame(60); got != 230 {
		t.Errorf("mapFrame(60) = %d, want 230", got)
	}
}

func TestEdgeTrimAndLipOutside(t *testing.T) {
	p := &Project{
		FPS: "24",
		Old: OldScript{
			Shots: []Shot{{
				ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
				SourceRange: Range{Start: "0", End: "100"},
			}},
			Cues: []Cue{{
				ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "A1",
				Line:        "We have to move now.",
				SourceRange: Range{Start: "10", End: "50"},
				LipRange:    &Range{Start: "5", End: "48"},
			}},
		},
		Current: CurrentCut{Shots: []Shot{{
			ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
			SourceRange: Range{Start: "13", End: "100"},
			Lines: []Line{{Character: "MARA", Text: "We have to move now.",
				LipRange: &Range{Start: "13", End: "48"}}},
		}}},
	}
	report, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	got := report.Cues[0]
	if got.Status != StatusRewrite {
		t.Errorf("status = %s, want rewrite; findings=%+v", got.Status, got.Findings)
	}
	assertFinding(t, &got, "edge_trimmed")
	assertFinding(t, &got, "old_lip_outside_cue")
}

func TestNoRangeIntersectionDeletes(t *testing.T) {
	p := &Project{
		FPS: "24",
		Old: OldScript{
			Cues: []Cue{{
				ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "A1",
				Line:        "We have to move now.",
				SourceRange: Range{Start: "10", End: "50"},
			}},
		},
		Current: CurrentCut{Shots: []Shot{{
			ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
			SourceRange: Range{Start: "60", End: "100"},
			Lines:       []Line{{Character: "MARA", Text: "We have to move now."}},
		}}},
	}
	report, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	got := report.Cues[0]
	if got.Status != StatusDelete {
		t.Errorf("status = %s, want delete; findings=%+v", got.Status, got.Findings)
	}
	assertFinding(t, &got, "source_removed")
}

func TestDropFrameAnalysis(t *testing.T) {
	p := &Project{
		FPS: "29.97",
		Old: OldScript{Cues: []Cue{{
			ID: "C1", Character: "MARA", ShotID: "SH1", SourceID: "A1",
			Line:        "We have to move now.",
			SourceRange: Range{Start: "00:00:01;00", End: "00:00:02;00"},
			LipRange:    &Range{Start: "00:00:01;05", End: "00:00:01;20"},
		}}},
		Current: CurrentCut{Shots: []Shot{{
			ID: "SH1", Scene: "S1", Shot: "1", SourceID: "A1",
			SourceRange: Range{Start: "00:00:01;00", End: "00:00:03;00"},
			Lines: []Line{{Character: "MARA", Text: "We have to move now.",
				LipRange: &Range{Start: "00:00:01;05", End: "00:00:01;20"}}},
		}}},
	}
	report, err := Analyze(p)
	if err != nil {
		t.Fatal(err)
	}
	if report.Timecode != "df" {
		t.Errorf("timecode mode = %q, want df", report.Timecode)
	}
	got := report.Cues[0]
	if got.Status != StatusDub {
		t.Errorf("status = %s, want dub; findings=%+v", got.Status, got.Findings)
	}
	if got.Source.OldRange.StartFrame != 30 || got.Source.OldRange.EndFrame != 60 {
		t.Errorf("drop-frame source = %d..%d, want 30..60",
			got.Source.OldRange.StartFrame, got.Source.OldRange.EndFrame)
	}
}

func TestReportWriters(t *testing.T) {
	project, err := LoadProject("../../testdata/project.json")
	if err != nil {
		t.Fatal(err)
	}
	report, err := Analyze(project)
	if err != nil {
		t.Fatal(err)
	}
	var text bytes.Buffer
	if err := WriteText(&text, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text.String(), "仍可配音") || !strings.Contains(text.String(), "依据") {
		t.Errorf("text report missing expected content:\n%s", text.String())
	}
	var js bytes.Buffer
	if err := WriteJSON(&js, report); err != nil {
		t.Fatal(err)
	}
	var decoded Report
	if err := json.Unmarshal(js.Bytes(), &decoded); err != nil {
		t.Fatalf("JSON report is invalid: %v", err)
	}
	if decoded.Summary != report.Summary {
		t.Errorf("JSON summary = %+v, want %+v", decoded.Summary, report.Summary)
	}
}

func cueMap(report *Report) map[string]*CueResult {
	out := make(map[string]*CueResult, len(report.Cues))
	for i := range report.Cues {
		out[report.Cues[i].CueID] = &report.Cues[i]
	}
	return out
}

func assertFinding(t *testing.T, result *CueResult, code string) {
	t.Helper()
	for _, finding := range result.Findings {
		if finding.Code == code {
			return
		}
	}
	t.Errorf("%s missing finding %q; got %+v", result.CueID, code, result.Findings)
}

func assertFindingSeverity(t *testing.T, result *CueResult) {
	t.Helper()
	var fail, warn bool
	for _, finding := range result.Findings {
		switch finding.Severity {
		case "fail":
			fail = true
		case "warn":
			warn = true
		}
	}
	switch result.Status {
	case StatusDub:
		if fail || warn {
			t.Errorf("%s is dub but has warn/fail findings: %+v", result.CueID, result.Findings)
		}
	case StatusRewrite:
		if fail || !warn {
			t.Errorf("%s is rewrite but severity set is inconsistent: %+v", result.CueID, result.Findings)
		}
	case StatusDelete:
		if !fail {
			t.Errorf("%s is delete but has no fail finding: %+v", result.CueID, result.Findings)
		}
	}
}
