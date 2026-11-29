package reanchor

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type frameView struct {
	Frame    Frame  `json:"frame"`
	Timecode string `json:"timecode"`
}

type placementView struct {
	ClipID string     `json:"clip_id"`
	Track  int        `json:"track"`
	Start  frameView  `json:"start"`
	End    *frameView `json:"end,omitempty"`
}

type candidateView struct {
	ClipID    string     `json:"clip_id"`
	Track     int        `json:"track"`
	Start     frameView  `json:"start"`
	End       *frameView `json:"end,omitempty"`
	Score     float64    `json:"score"`
	Signals   []Signal   `json:"signals"`
	Reasons   []string   `json:"reasons,omitempty"`
	Conflicts []string   `json:"conflicts,omitempty"`
	IsSplit   bool       `json:"is_split,omitempty"`
}

type resultView struct {
	AnnotationID string          `json:"annotation_id"`
	Status       string          `json:"status"`
	Placement    *placementView  `json:"placement,omitempty"`
	Candidates   []candidateView `json:"candidates,omitempty"`
	Warnings     []string        `json:"warnings,omitempty"`
	Trace        []string        `json:"trace,omitempty"`
	Original     json.RawMessage `json:"original"`
	Annotation   Annotation      `json:"annotation"`
}

type reportView struct {
	OldRevision string       `json:"old_revision"`
	NewRevision string       `json:"new_revision"`
	FPS         int          `json:"fps"`
	Summary     summaryView  `json:"summary"`
	Results     []resultView `json:"results"`
}

type summaryView struct {
	Resolved  int `json:"resolved"`
	Ambiguous int `json:"ambiguous"`
	Unmatched int `json:"unmatched"`
	Total     int `json:"total"`
}

func viewFrame(f Frame, fps int) frameView {
	return frameView{Frame: f, Timecode: FormatTimecode(f, fps)}
}

func optionalFrame(f Frame, fps int) *frameView {
	if f <= 0 {
		return nil
	}
	v := viewFrame(f, fps)
	return &v
}

func buildView(report ReanchorReport) reportView {
	view := reportView{
		OldRevision: report.OldRevision,
		NewRevision: report.NewRevision,
		FPS:         report.FPS,
		Summary: summaryView{
			Resolved:  report.Resolved,
			Ambiguous: report.Ambiguous,
			Unmatched: report.Unmatched,
			Total:     len(report.Results),
		},
		Results: make([]resultView, 0, len(report.Results)),
	}
	for _, r := range report.Results {
		rv := resultView{
			AnnotationID: r.AnnotationID,
			Status:       r.Status,
			Warnings:     r.Warnings,
			Trace:        r.Trace,
			Original:     r.Original,
			Annotation:   r.Annotation,
			Candidates:   make([]candidateView, 0, len(r.Candidates)),
		}
		if r.Placement != nil {
			rv.Placement = &placementView{
				ClipID: r.Placement.ClipID,
				Track:  r.Placement.Track,
				Start:  viewFrame(r.Placement.Start, report.FPS),
				End:    optionalFrame(r.Placement.End, report.FPS),
			}
		}
		for _, c := range r.Candidates {
			rv.Candidates = append(rv.Candidates, candidateView{
				ClipID:    c.ClipID,
				Track:     c.Track,
				Start:     viewFrame(c.Start, report.FPS),
				End:       optionalFrame(c.End, report.FPS),
				Score:     c.Score,
				Signals:   c.Signals,
				Reasons:   c.Reasons,
				Conflicts: c.Conflicts,
				IsSplit:   c.IsSplit,
			})
		}
		view.Results = append(view.Results, rv)
	}
	return view
}

// WriteJSONReport writes the full auditable report, including every original
// annotation payload, to path.
func WriteJSONReport(path string, report ReanchorReport) error {
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(buildView(report)); err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		return fmt.Errorf("write report %s: %w", path, err)
	}
	return nil
}
