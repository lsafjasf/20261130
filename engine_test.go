package reanchor

import "encoding/json"

func mustRecord(ann Annotation) AnnotationRecord {
	raw, _ := json.Marshal(ann)
	return AnnotationRecord{Annotation: ann, Raw: raw}
}

// movedScenes builds an old timeline of three scenes and a new timeline where
// the scenes have been reordered and one was trimmed.
func movedScenes() (Timeline, Timeline) {
	old := Timeline{
		Revision: "v1", FPS: 25,
		Clips: []Clip{
			{ID: "c1", SourceID: "A", Track: 0, SourceIn: 0, SourceOut: 100,
				TimelineIn: 0, TimelineOut: 100, ContentHash: EncodeHash(0x1111000000000000)},
			{ID: "c2", SourceID: "B", Track: 0, SourceIn: 0, SourceOut: 100,
				TimelineIn: 100, TimelineOut: 200, ContentHash: EncodeHash(0x2222000000000000)},
			{ID: "c3", SourceID: "C", Track: 0, SourceIn: 0, SourceOut: 100,
				TimelineIn: 200, TimelineOut: 300, ContentHash: EncodeHash(0x3333000000000000)},
		},
	}
	// New order: C, A(trimmed), B. c1 kept its id; c4/c5 got fresh ids.
	new := Timeline{
		Revision: "v2", FPS: 25,
		Clips: []Clip{
			{ID: "c4", SourceID: "C", Track: 0, SourceIn: 0, SourceOut: 100,
				TimelineIn: 0, TimelineOut: 100, ContentHash: EncodeHash(0x3333000000000000)},
			{ID: "c1", SourceID: "A", Track: 0, SourceIn: 10, SourceOut: 90,
				TimelineIn: 100, TimelineOut: 180, ContentHash: EncodeHash(0x1111000000000000)},
			{ID: "c5", SourceID: "B", Track: 0, SourceIn: 0, SourceOut: 100,
				TimelineIn: 180, TimelineOut: 280, ContentHash: EncodeHash(0x2222000000000000)},
		},
	}
	return old, new
}
