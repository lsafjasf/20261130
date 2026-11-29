package reanchor

import (
	"encoding/json"
	"fmt"
	"os"
)

// inputClip is the on-disk clip representation. Frame fields accept either a
// bare integer frame count or an HH:MM:SS:FF timecode string.
type inputClip struct {
	ID          string    `json:"id"`
	SourceID    string    `json:"source_id"`
	Track       int       `json:"track"`
	SourceIn    frameOrTC `json:"source_in"`
	SourceOut   frameOrTC `json:"source_out"`
	TimelineIn  frameOrTC `json:"timeline_in"`
	TimelineOut frameOrTC `json:"timeline_out"`
	Speed       int       `json:"speed_pct,omitempty"`
	ContentHash string    `json:"content_hash,omitempty"`
}

type inputTimeline struct {
	Revision string      `json:"revision"`
	FPS      int         `json:"fps"`
	Clips    []inputClip `json:"clips"`
}

type inputAnchor struct {
	OldClipID        string    `json:"old_clip_id,omitempty"`
	OldTimelineFrame frameOrTC `json:"old_timeline_frame,omitempty"`
	SourceID         string    `json:"source_id,omitempty"`
	SourceFrame      frameOrTC `json:"source_frame,omitempty"`
	FrameHash        string    `json:"frame_hash,omitempty"`
}

type inputAnnotation struct {
	ID      string       `json:"id"`
	Author  string       `json:"author,omitempty"`
	Text    string       `json:"text"`
	Start   inputAnchor  `json:"start"`
	End     *inputAnchor `json:"end,omitempty"`
	Tags    []string     `json:"tags,omitempty"`
	Created string       `json:"created,omitempty"`
}

type inputAnnotationFile struct {
	Annotations []json.RawMessage `json:"annotations"`
}

// frameOrTC unmarshals either a JSON number (frame count) or a JSON string
// holding a timecode / frame count.
type frameOrTC struct {
	Frame Frame
	Set   bool
}

func (f *frameOrTC) UnmarshalJSON(data []byte) error {
	f.Set = true
	var n int64
	if err := json.Unmarshal(data, &n); err == nil {
		f.Frame = Frame(n)
		return nil
	}
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("frame field must be a number or timecode string, got %s", string(data))
	}
	if s == "" {
		f.Set = false
		return nil
	}
	parsed, err := ParseTimecode(s, 0)
	if err != nil {
		return err
	}
	f.Frame = parsed
	return nil
}

// LoadTimeline reads and converts a timeline document.
func LoadTimeline(path string) (Timeline, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Timeline{}, fmt.Errorf("read timeline %s: %w", path, err)
	}
	var in inputTimeline
	if err := json.Unmarshal(raw, &in); err != nil {
		return Timeline{}, fmt.Errorf("parse timeline %s: %w", path, err)
	}
	if in.FPS <= 0 {
		return Timeline{}, fmt.Errorf("timeline %s requires a positive fps", path)
	}
	tl := Timeline{Revision: in.Revision, FPS: in.FPS, Clips: make([]Clip, 0, len(in.Clips))}
	for i, c := range in.Clips {
		if c.ID == "" {
			return Timeline{}, fmt.Errorf("timeline %s clip #%d missing id", path, i)
		}
		if c.SourceOut.Frame <= c.SourceIn.Frame {
			return Timeline{}, fmt.Errorf("timeline %s clip %s has empty source range", path, c.ID)
		}
		if c.TimelineOut.Frame <= c.TimelineIn.Frame {
			return Timeline{}, fmt.Errorf("timeline %s clip %s has empty timeline range", path, c.ID)
		}
		tl.Clips = append(tl.Clips, Clip{
			ID:          c.ID,
			SourceID:    c.SourceID,
			Track:       c.Track,
			SourceIn:    c.SourceIn.Frame,
			SourceOut:   c.SourceOut.Frame,
			TimelineIn:  c.TimelineIn.Frame,
			TimelineOut: c.TimelineOut.Frame,
			Speed:       c.Speed,
			ContentHash: c.ContentHash,
		})
	}
	return tl, nil
}

// LoadAnnotations reads annotations while retaining each record's exact JSON.
func LoadAnnotations(path string) ([]AnnotationRecord, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read annotations %s: %w", path, err)
	}
	var doc inputAnnotationFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse annotations %s: %w", path, err)
	}
	records := make([]AnnotationRecord, 0, len(doc.Annotations))
	for i, item := range doc.Annotations {
		var in inputAnnotation
		if err := json.Unmarshal(item, &in); err != nil {
			return nil, fmt.Errorf("parse annotation #%d in %s: %w", i, path, err)
		}
		if in.ID == "" {
			return nil, fmt.Errorf("annotation #%d in %s missing id", i, path)
		}
		ann := Annotation{
			ID:      in.ID,
			Author:  in.Author,
			Text:    in.Text,
			Start:   convertAnchor(in.Start),
			Tags:    in.Tags,
			Created: in.Created,
		}
		if in.End != nil {
			end := convertAnchor(*in.End)
			ann.End = &end
		}
		records = append(records, AnnotationRecord{Annotation: ann, Raw: item})
	}
	return records, nil
}

func convertAnchor(in inputAnchor) Anchor {
	return Anchor{
		OldClipID:        in.OldClipID,
		OldTimelineFrame: in.OldTimelineFrame.Frame,
		SourceID:         in.SourceID,
		SourceFrame:      in.SourceFrame.Frame,
		FrameHash:        in.FrameHash,
	}
}
