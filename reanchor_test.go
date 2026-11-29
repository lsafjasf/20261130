package reanchor

import (
	"strings"
	"testing"
)

func TestReanchorMovedScenesBySourceRange(t *testing.T) {
	old, newTL := movedScenes()

	// Annotation sat on c2 at old timeline frame 140 -> source B frame 40.
	// It carries no source coordinates, only legacy anchors.
	ann := Annotation{
		ID:   "n1",
		Text: "tighten reaction",
		Start: Anchor{
			OldClipID:        "c2",
			OldTimelineFrame: 140,
		},
	}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]

	if r.Status != StatusResolved {
		t.Fatalf("status = %s, want resolved; warnings=%v", r.Status, r.Warnings)
	}
	if r.Placement.ClipID != "c5" {
		t.Fatalf("clip = %s, want c5", r.Placement.ClipID)
	}
	// Source B frame 40 maps to timeline 180 + 40 = 220.
	if r.Placement.Start != 220 {
		t.Fatalf("start = %d, want 220", r.Placement.Start)
	}
	if len(r.Original) == 0 {
		t.Fatal("original annotation payload not retained")
	}
	if !containsTrace(r.Trace, "derived source") {
		t.Fatalf("expected anchor derivation trace, got %v", r.Trace)
	}
}

func TestReanchorResolvesPreservedClipWithContent(t *testing.T) {
	old, newTL := movedScenes()
	// Note on c1 (source A) frame 50; after trimming the window starts at 10,
	// so source frame 50 now maps to timeline 100 + (50-10) = 140.
	ann := Annotation{
		ID:    "n2",
		Text:  "color warm",
		Start: Anchor{SourceID: "A", SourceFrame: 50, FrameHash: EncodeHash(0x1111000000000000)},
	}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusResolved {
		t.Fatalf("status = %s, want resolved", r.Status)
	}
	if r.Placement.ClipID != "c1" || r.Placement.Start != 140 {
		t.Fatalf("placement = %+v, want c1@140", r.Placement)
	}
}

func TestReanchorTiedReusedSourceIsAmbiguous(t *testing.T) {
	old := Timeline{Revision: "v1", FPS: 25, Clips: []Clip{
		{ID: "c1", SourceID: "A", SourceIn: 0, SourceOut: 100, TimelineIn: 0, TimelineOut: 100},
	}}
	// Same source footage used twice on the new timeline.
	newTL := Timeline{Revision: "v2", FPS: 25, Clips: []Clip{
		{ID: "x1", SourceID: "A", SourceIn: 0, SourceOut: 100, TimelineIn: 0, TimelineOut: 100},
		{ID: "x2", SourceID: "A", SourceIn: 0, SourceOut: 100, TimelineIn: 200, TimelineOut: 300},
	}}
	ann := Annotation{ID: "n3", Text: "check sync", Start: Anchor{
		OldClipID: "c1", SourceID: "A", SourceFrame: 30,
	}}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusAmbiguous {
		t.Fatalf("status = %s, want ambiguous", r.Status)
	}
	if len(r.Candidates) != 2 {
		t.Fatalf("candidates = %d, want 2", len(r.Candidates))
	}
	if r.Candidates[0].Score != r.Candidates[1].Score {
		t.Fatalf("expected tied scores, got %.3f vs %.3f", r.Candidates[0].Score, r.Candidates[1].Score)
	}
}

func TestReanchorContentConflictIsAmbiguous(t *testing.T) {
	old, newTL := movedScenes()
	// Source range points at A/c1, but the frame hash belongs to source C.
	ann := Annotation{ID: "n4", Text: "wrong frame?", Start: Anchor{
		SourceID: "A", SourceFrame: 50,
		FrameHash: EncodeHash(0x333300000000000F),
	}}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusAmbiguous {
		t.Fatalf("status = %s, want ambiguous", r.Status)
	}
	if len(r.Candidates[0].Conflicts) == 0 {
		t.Fatalf("expected content conflict on top candidate: %+v", r.Candidates[0])
	}
}

func TestReanchorRangeSplitAcrossCutIsAmbiguous(t *testing.T) {
	old := Timeline{Revision: "v1", FPS: 25, Clips: []Clip{
		{ID: "c1", SourceID: "A", SourceIn: 0, SourceOut: 200, TimelineIn: 0, TimelineOut: 200},
	}}
	// The single source A clip was cut into two clips on the new timeline.
	newTL := Timeline{Revision: "v2", FPS: 25, Clips: []Clip{
		{ID: "p1", SourceID: "A", SourceIn: 0, SourceOut: 100, TimelineIn: 0, TimelineOut: 100},
		{ID: "p2", SourceID: "A", SourceIn: 100, SourceOut: 200, TimelineIn: 500, TimelineOut: 600},
	}}
	ann := Annotation{ID: "n5", Text: "range note",
		Start: Anchor{SourceID: "A", SourceFrame: 40},
		End:   &Anchor{SourceID: "A", SourceFrame: 140},
	}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusAmbiguous {
		t.Fatalf("status = %s, want ambiguous", r.Status)
	}
	splitCount := 0
	frames := map[string]Frame{}
	for _, c := range r.Candidates {
		if c.IsSplit {
			splitCount++
			frames[c.ClipID] = c.Start
		}
	}
	if splitCount != 2 {
		t.Fatalf("split candidates = %d, want 2; %+v", splitCount, r.Candidates)
	}
	// Start side maps source 40 -> timeline 40; end side source 140 -> 540.
	if frames["p1"] != 40 || frames["p2"] != 540 {
		t.Fatalf("split frames = %+v, want p1=40 p2=540", frames)
	}
}

func TestReanchorRemovedSourceFallsBackToContentNearMiss(t *testing.T) {
	old := Timeline{Revision: "v1", FPS: 25, Clips: []Clip{
		{ID: "c1", SourceID: "A", SourceIn: 0, SourceOut: 100,
			TimelineIn: 0, TimelineOut: 100, ContentHash: EncodeHash(0xABCD000000000000)},
	}}
	// Source A is gone, but visually identical footage was re-imported as Z.
	newTL := Timeline{Revision: "v2", FPS: 25, Clips: []Clip{
		{ID: "z1", SourceID: "Z", SourceIn: 0, SourceOut: 100,
			TimelineIn: 300, TimelineOut: 400, ContentHash: EncodeHash(0xABCD000000000001)},
		{ID: "z2", SourceID: "Q", SourceIn: 0, SourceOut: 100,
			TimelineIn: 400, TimelineOut: 500, ContentHash: EncodeHash(0x0000000000000001)},
	}}
	ann := Annotation{ID: "n6", Text: "missing media note", Start: Anchor{
		OldClipID: "c1", SourceID: "A", SourceFrame: 20,
		FrameHash: EncodeHash(0xABCD000000000000),
	}}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusUnmatched {
		t.Fatalf("status = %s, want unmatched", r.Status)
	}
	if len(r.Candidates) != 1 || r.Candidates[0].ClipID != "z1" {
		t.Fatalf("near miss = %+v, want only z1", r.Candidates)
	}
}

func TestReanchorSpeedAdjustmentMapsFrame(t *testing.T) {
	old := Timeline{Revision: "v1", FPS: 25, Clips: []Clip{
		{ID: "c1", SourceID: "A", SourceIn: 0, SourceOut: 100, TimelineIn: 0, TimelineOut: 100},
	}}
	// 50% speed: 100 source frames occupy 200 timeline frames.
	newTL := Timeline{Revision: "v2", FPS: 25, Clips: []Clip{
		{ID: "c1", SourceID: "A", SourceIn: 0, SourceOut: 100,
			TimelineIn: 0, TimelineOut: 200, Speed: 50, ContentHash: EncodeHash(0x5555000000000000)},
	}}
	ann := Annotation{ID: "n7", Text: "slow-mo note",
		Start: Anchor{SourceID: "A", SourceFrame: 40, FrameHash: EncodeHash(0x5555000000000000)}}
	report := Reanchor(old, newTL, []AnnotationRecord{mustRecord(ann)}, DefaultConfig())
	r := report.Results[0]
	if r.Status != StatusResolved || r.Placement.Start != 80 {
		t.Fatalf("result = %+v, want resolved@80", r.Placement)
	}
}

func containsTrace(trace []string, fragment string) bool {
	for _, line := range trace {
		if strings.Contains(line, fragment) {
			return true
		}
	}
	return false
}
