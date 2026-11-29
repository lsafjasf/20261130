// Package adr aligns a legacy ADR cue sheet with a revised picture cut.
// It maps old source ranges and lip intervals onto current source ranges,
// compares dialogue, and emits auditable dub/rewrite/delete decisions.
package adr

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Project is the input document. Source ranges are half-open: [start, end).
// A bare number in a range is a frame count; otherwise it is a timecode such
// as 01:00:04:12, 01:00:04;12 (drop frame), or 01:00:04.500.
type Project struct {
	Title    string     `json:"title,omitempty"`
	FPS      FrameRate  `json:"fps"`
	Timecode string     `json:"timecode,omitempty"` // "ndf", "df", or "auto"
	Old      OldScript  `json:"old"`
	Current  CurrentCut `json:"current"`
	Options  Options    `json:"options,omitempty"`
}

type OldScript struct {
	Revision string `json:"revision,omitempty"`
	Shots    []Shot `json:"shots,omitempty"`
	Cues     []Cue  `json:"cues"`
}

type CurrentCut struct {
	Revision string `json:"revision,omitempty"`
	Shots    []Shot `json:"shots"`
}

type Shot struct {
	ID          string `json:"id,omitempty"`
	Scene       string `json:"scene,omitempty"`
	Shot        string `json:"shot,omitempty"`
	SourceID    string `json:"source_id,omitempty"`
	SourceRange Range  `json:"source_range"`
	Lines       []Line `json:"lines,omitempty"`
}

type Cue struct {
	ID          string  `json:"id"`
	Character   string  `json:"character"`
	Scene       string  `json:"scene,omitempty"`
	Shot        string  `json:"shot,omitempty"`
	ShotID      string  `json:"shot_id,omitempty"`
	SourceID    string  `json:"source_id,omitempty"`
	Line        string  `json:"line"`
	SourceRange Range   `json:"source_range"`
	LipRange    *Range  `json:"lip_range,omitempty"`
	LipRanges   []Range `json:"lip_ranges,omitempty"`
	Note        string  `json:"note,omitempty"`
}

type Line struct {
	ID        string  `json:"id,omitempty"`
	Character string  `json:"character"`
	Text      string  `json:"text"`
	LipRange  *Range  `json:"lip_range,omitempty"`
	LipRanges []Range `json:"lip_ranges,omitempty"`
}

type Range struct {
	Start Mark `json:"start"`
	End   Mark `json:"end"`
}

// Mark accepts either a JSON string or a JSON number. Numbers are frame
// counts. A string without a colon is also a frame count.
type Mark string

// FrameRate accepts a JSON string ("24000/1001") or a JSON number (24).
type FrameRate string

func (f *FrameRate) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = FrameRate(strings.TrimSpace(s))
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return fmt.Errorf("fps must be a string or number: %w", err)
	}
	*f = FrameRate(n.String())
	return nil
}

func (m *Mark) UnmarshalJSON(data []byte) error {
	if len(data) > 0 && data[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*m = Mark(strings.TrimSpace(s))
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(data, &n); err != nil {
		return fmt.Errorf("time mark must be a string or frame number: %w", err)
	}
	if _, err := strconv.ParseInt(n.String(), 10, 64); err != nil {
		return fmt.Errorf("numeric time mark must be a whole frame count: %q", n)
	}
	*m = Mark(n.String())
	return nil
}

// Options are the decision thresholds. They are copied and filled with
// defaults before analysis, then echoed in the report for auditability.
type Options struct {
	KeepDialogue    float64 `json:"keep_dialogue_similarity,omitempty"`
	RelatedDialogue float64 `json:"related_dialogue_similarity,omitempty"`
	KeepLip         float64 `json:"keep_lip_coverage,omitempty"`
	KeepRetain      float64 `json:"keep_retain_ratio,omitempty"`
	DeleteRetain    float64 `json:"delete_retain_ratio,omitempty"`
	MaxScaleDelta   float64 `json:"max_scale_delta,omitempty"`
	EdgeTolerance   int64   `json:"edge_tolerance_frames,omitempty"`
}

func DefaultOptions() Options {
	return Options{
		KeepDialogue:    0.92,
		RelatedDialogue: 0.35,
		KeepLip:         0.80,
		KeepRetain:      0.90,
		DeleteRetain:    0.20,
		MaxScaleDelta:   0.10,
		EdgeTolerance:   2,
	}
}

func (o *Options) applyDefaults() {
	d := DefaultOptions()
	if o.KeepDialogue == 0 {
		o.KeepDialogue = d.KeepDialogue
	}
	if o.RelatedDialogue == 0 {
		o.RelatedDialogue = d.RelatedDialogue
	}
	if o.KeepLip == 0 {
		o.KeepLip = d.KeepLip
	}
	if o.KeepRetain == 0 {
		o.KeepRetain = d.KeepRetain
	}
	if o.DeleteRetain == 0 {
		o.DeleteRetain = d.DeleteRetain
	}
	if o.MaxScaleDelta == 0 {
		o.MaxScaleDelta = d.MaxScaleDelta
	}
	if o.EdgeTolerance == 0 {
		o.EdgeTolerance = d.EdgeTolerance
	}
}

func LoadProject(path string) (*Project, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	p.Options.applyDefaults()
	return &p, nil
}

func (p *Project) validate() error {
	if strings.TrimSpace(string(p.FPS)) == "" {
		return fmt.Errorf("fps is required")
	}
	if len(p.Old.Cues) == 0 {
		return fmt.Errorf("old.cues is empty")
	}
	if len(p.Current.Shots) == 0 {
		return fmt.Errorf("current.shots is empty")
	}
	seen := make(map[string]bool, len(p.Old.Cues))
	for i := range p.Old.Cues {
		c := &p.Old.Cues[i]
		if strings.TrimSpace(c.ID) == "" {
			return fmt.Errorf("old.cues[%d].id is required", i)
		}
		if seen[c.ID] {
			return fmt.Errorf("duplicate cue id %q", c.ID)
		}
		seen[c.ID] = true
		if strings.TrimSpace(c.Character) == "" {
			return fmt.Errorf("cue %q: character is required", c.ID)
		}
	}
	for i := range p.Current.Shots {
		s := &p.Current.Shots[i]
		if strings.TrimSpace(string(s.SourceRange.Start)) == "" || strings.TrimSpace(string(s.SourceRange.End)) == "" {
			return fmt.Errorf("current.shots[%d]: source_range start and end are required", i)
		}
	}
	if err := p.Options.validate(); err != nil {
		return err
	}
	switch strings.ToLower(strings.TrimSpace(p.Timecode)) {
	case "", "auto", "ndf", "df":
	default:
		return fmt.Errorf("timecode must be auto, ndf, or df, got %q", p.Timecode)
	}
	return nil
}

func (o Options) validate() error {
	checks := []struct {
		name  string
		value float64
	}{
		{"keep_dialogue_similarity", o.KeepDialogue},
		{"related_dialogue_similarity", o.RelatedDialogue},
		{"keep_lip_coverage", o.KeepLip},
		{"keep_retain_ratio", o.KeepRetain},
		{"delete_retain_ratio", o.DeleteRetain},
	}
	for _, c := range checks {
		if c.value < 0 || c.value > 1 {
			return fmt.Errorf("options.%s must be in [0,1], got %v", c.name, c.value)
		}
	}
	if o.DeleteRetain >= o.KeepRetain {
		return fmt.Errorf("options.delete_retain_ratio must be below keep_retain_ratio")
	}
	if o.RelatedDialogue > o.KeepDialogue {
		return fmt.Errorf("options.related_dialogue_similarity must not exceed keep_dialogue_similarity")
	}
	if o.MaxScaleDelta <= 0 {
		return fmt.Errorf("options.max_scale_delta must be positive")
	}
	if o.EdgeTolerance < 0 {
		return fmt.Errorf("options.edge_tolerance_frames cannot be negative")
	}
	return nil
}
