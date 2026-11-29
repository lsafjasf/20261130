package reanchor

import "encoding/json"

// Clip describes one placed shot on a timeline.
//
// A clip is the same source material (SourceID) cut at [SourceIn, SourceOut)
// and placed on the timeline at [TimelineIn, TimelineOut). Moving a scene
// only changes the timeline placement; trimming changes the source window.
type Clip struct {
	ID          string `json:"id"`
	SourceID    string `json:"source_id"`
	Track       int    `json:"track"`
	SourceIn    Frame  `json:"source_in"`
	SourceOut   Frame  `json:"source_out"`
	TimelineIn  Frame  `json:"timeline_in"`
	TimelineOut Frame  `json:"timeline_out"`
	Speed       int    `json:"speed_pct,omitempty"`

	// ContentHash is a perceptual fingerprint of the visible frame(s).
	// Exact equality means identical pixels; a Hamming distance below the
	// configured threshold means perceptually equivalent content.
	ContentHash string `json:"content_hash,omitempty"`
}

// Duration returns the on-timeline length of the clip.
func (c Clip) Duration() Frame {
	if c.TimelineOut <= c.TimelineIn {
		return 0
	}
	return c.TimelineOut - c.TimelineIn
}

// SourceDuration returns the length of the source window (in source frames).
func (c Clip) SourceDuration() Frame {
	if c.SourceOut <= c.SourceIn {
		return 0
	}
	return c.SourceOut - c.SourceIn
}

// ContainsSource reports whether the clip covers the given source frame.
func (c Clip) ContainsSource(source Frame) bool {
	return c.SourceID != "" && source >= c.SourceIn && source < c.SourceOut
}

// MapToTimeline converts a source frame into a timeline frame, accounting for
// playback speed. The frame must fall inside the clip's source window.
func (c Clip) MapToTimeline(source Frame) Frame {
	speed := c.Speed
	if speed <= 0 {
		speed = 100
	}
	offset := (source-c.SourceIn)*100 + Frame(speed)/2
	return c.TimelineIn + offset/Frame(speed)
}

// Timeline is one revision of the edit.
type Timeline struct {
	Revision string `json:"revision"`
	FPS      int    `json:"fps"`
	Clips    []Clip `json:"clips"`
}

// Anchor captures every locator that was attached to the annotation when it
// was written against the old timeline.
type Anchor struct {
	// OldClipID identifies the clip the note originally sat on.
	OldClipID string `json:"old_clip_id,omitempty"`
	// OldTimelineFrame is the frame number on the old timeline.
	OldTimelineFrame Frame `json:"old_timeline_frame,omitempty"`
	// SourceID / SourceFrame locate the same media in source time. This is the
	// primary signal because it survives scene moves.
	SourceID    string `json:"source_id,omitempty"`
	SourceFrame Frame  `json:"source_frame,omitempty"`
	// FrameHash is the perceptual fingerprint of the annotated frame.
	FrameHash string `json:"frame_hash,omitempty"`
}

// Annotation is a director note plus everything needed to re-locate it.
type Annotation struct {
	ID      string   `json:"id"`
	Author  string   `json:"author,omitempty"`
	Text    string   `json:"text"`
	Start   Anchor   `json:"start"`
	End     *Anchor  `json:"end,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Created string   `json:"created,omitempty"`
}

// AnnotationRecord keeps the typed annotation together with the exact JSON
// bytes that were supplied, so exports can always reproduce the original note.
type AnnotationRecord struct {
	Annotation Annotation
	Raw        json.RawMessage
}

// Scoring weights shared by the engine and its tests.
const (
	WeightSourceExact    = 0.55
	WeightContentPercept = 0.25
	WeightClipID         = 0.10
	WeightTimelineProx   = 0.10
)

// Signal is one piece of evidence that supported a candidate.
type Signal struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	Weight  float64 `json:"weight"`
}

// Candidate is a possible new home for an annotation.
type Candidate struct {
	ClipID    string   `json:"clip_id"`
	Track     int      `json:"track"`
	Start     Frame    `json:"start_frame"`
	End       Frame    `json:"end_frame,omitempty"`
	Score     float64  `json:"score"`
	Signals   []Signal `json:"signals"`
	Reasons   []string `json:"reasons,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	IsSplit   bool     `json:"is_split,omitempty"`
}

// Placement is the chosen position when the match is unambiguous.
type Placement struct {
	ClipID string `json:"clip_id"`
	Track  int    `json:"track"`
	Start  Frame  `json:"start_frame"`
	End    Frame  `json:"end_frame,omitempty"`
}

// Result is the re-anchoring outcome for a single annotation.
type Result struct {
	AnnotationID string      `json:"annotation_id"`
	Status       string      `json:"status"`
	Placement    *Placement  `json:"placement,omitempty"`
	Candidates   []Candidate `json:"candidates,omitempty"`
	Warnings     []string    `json:"warnings,omitempty"`
	Trace        []string    `json:"trace,omitempty"`

	// Original preserves the exact input JSON for later audit.
	Original   json.RawMessage `json:"original"`
	Annotation Annotation      `json:"annotation"`
}

// ReanchorReport is the full output for one old -> new timeline migration.
type ReanchorReport struct {
	OldRevision string   `json:"old_revision"`
	NewRevision string   `json:"new_revision"`
	FPS         int      `json:"fps"`
	Results     []Result `json:"results"`

	Resolved  int `json:"resolved_count"`
	Ambiguous int `json:"ambiguous_count"`
	Unmatched int `json:"unmatched_count"`
}

// Status values returned by the engine.
const (
	StatusResolved  = "resolved"
	StatusAmbiguous = "ambiguous"
	StatusUnmatched = "unmatched"
)
