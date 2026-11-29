package reanchor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

const oldTimelineJSON = `{
  "revision": "v1",
  "fps": 25,
  "clips": [
    {"id": "c1", "source_id": "A", "track": 0,
     "source_in": "00:00:00:00", "source_out": "00:00:04:00",
     "timeline_in": "00:00:00:00", "timeline_out": "00:00:04:00",
     "content_hash": "1111000000000000"},
    {"id": "c2", "source_id": "B", "track": 0,
     "source_in": 0, "source_out": 100,
     "timeline_in": 100, "timeline_out": 200,
     "content_hash": "2222000000000000"}
  ]
}`

const newTimelineJSON = `{
  "revision": "v2",
  "fps": 25,
  "clips": [
    {"id": "c5", "source_id": "B", "track": 1,
     "source_in": 0, "source_out": 100,
     "timeline_in": 0, "timeline_out": 100,
     "content_hash": "2222000000000000"},
    {"id": "c1", "source_id": "A", "track": 1,
     "source_in": 0, "source_out": 100,
     "timeline_in": 500, "timeline_out": 600,
     "content_hash": "1111000000000000"}
  ]
}`

const annotationsJSON = `{
  "annotations": [
    {"id": "note-1", "author": "director", "text": "hold longer",
     "start": {"old_clip_id": "c2", "old_timeline_frame": "00:00:05:10",
               "frame_hash": "2222000000000000"},
     "created": "2026-11-29T10:00:00Z"},
    {"id": "note-2", "text": "color grade",
     "start": {"source_id": "A", "source_frame": 25, "frame_hash": "1111000000000000"}}
  ]
}`

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func TestLoadReanchorAndExportRoundTrip(t *testing.T) {
	dir := t.TempDir()
	oldPath := writeFile(t, dir, "old.json", oldTimelineJSON)
	newPath := writeFile(t, dir, "new.json", newTimelineJSON)
	notesPath := writeFile(t, dir, "notes.json", annotationsJSON)

	oldTL, err := LoadTimeline(oldPath)
	if err != nil {
		t.Fatal(err)
	}
	newTL, err := LoadTimeline(newPath)
	if err != nil {
		t.Fatal(err)
	}
	records, err := LoadAnnotations(notesPath)
	if err != nil {
		t.Fatal(err)
	}

	if len(records) != 2 {
		t.Fatalf("records = %d, want 2", len(records))
	}
	if !json.Valid(records[0].Raw) {
		t.Fatal("retained raw annotation is not valid JSON")
	}

	report := Reanchor(oldTL, newTL, records, DefaultConfig())
	if report.Resolved != 2 || report.Ambiguous != 0 || report.Unmatched != 0 {
		t.Fatalf("summary = +%v", report)
	}

	// note-1: old c2 at 135 -> source B frame 35 -> new c5 timeline frame 35.
	r1 := report.Results[0]
	if r1.Placement.ClipID != "c5" || r1.Placement.Track != 1 || r1.Placement.Start != 35 {
		t.Fatalf("note-1 placement = %+v", r1.Placement)
	}

	jsonOut := filepath.Join(dir, "report.json")
	textOut := filepath.Join(dir, "report.txt")
	if err := WriteJSONReport(jsonOut, report); err != nil {
		t.Fatal(err)
	}
	if err := WriteTextReport(textOut, report); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	var exported map[string]any
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("exported report is not valid JSON: %v", err)
	}
	results := exported["results"].([]any)
	first := results[0].(map[string]any)
	if first["original"] == nil {
		t.Fatal("export missing original annotation payload")
	}
	placement := first["placement"].(map[string]any)
	start := placement["start"].(map[string]any)
	if start["timecode"] != "00:00:01:10" {
		t.Fatalf("timecode = %v, want 00:00:01:10", start["timecode"])
	}

	text, err := os.ReadFile(textOut)
	if err != nil {
		t.Fatal(err)
	}
	if len(text) == 0 || !containsString(string(text), "RESOLVED") {
		t.Fatalf("text report missing resolved entry:\n%s", text)
	}
}

func TestLoadRejectsInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	missingFPS := writeFile(t, dir, "bad.json", `{"revision":"v","clips":[]}`)
	if _, err := LoadTimeline(missingFPS); err == nil {
		t.Fatal("expected error for timeline without fps")
	}
	badTC := writeFile(t, dir, "bad2.json",
		`{"revision":"v","fps":25,"clips":[{"id":"c","source_id":"A",
		  "source_in":"nonsense","source_out":1,"timeline_in":0,"timeline_out":1}]}`)
	if _, err := LoadTimeline(badTC); err == nil {
		t.Fatal("expected error for unparsable timecode")
	}
}

func containsString(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
