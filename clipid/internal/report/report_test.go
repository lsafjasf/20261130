package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"clipid/internal/media"
)

func TestManifestJSONAndText(t *testing.T) {
	records := []*media.Record{
		{
			RelPath:    "2026-11-28/C0001.MP4",
			TargetName: "20261128_SN_09000000_abcd1234.mp4",
			TargetPath: "migrated/20261128/20261128_SN_09000000_abcd1234.mp4",
			SHA256:     strings.Repeat("a", 64),
			Conflicts: []media.Conflict{{
				Kind:        media.KindOriginalNameCollision,
				OtherPath:   "2026-11-29/C0001.MP4",
				Description: "same original file name across distinct paths",
				Resolution:  "migrated to deterministic name",
			}},
		},
	}
	m := BuildManifest([]string{"/vol/offline"}, "migrated", records)
	if m.Summary.Clips != 1 || m.Summary.OriginalNameCollisions != 1 {
		t.Fatalf("summary = %+v", m.Summary)
	}
	var buf bytes.Buffer
	if err := WriteJSON(&buf, m); err != nil {
		t.Fatal(err)
	}
	var roundTrip Manifest
	if err := json.Unmarshal(buf.Bytes(), &roundTrip); err != nil {
		t.Fatal(err)
	}
	if roundTrip.ClipCount != 1 {
		t.Fatalf("round trip clip count = %d", roundTrip.ClipCount)
	}

	buf.Reset()
	if err := WriteText(&buf, m); err != nil {
		t.Fatal(err)
	}
	text := buf.String()
	if !strings.Contains(text, "Original-name collisions") {
		t.Fatalf("text report missing section:\n%s", text)
	}
	if !strings.Contains(text, "2026-11-29/C0001.MP4") {
		t.Fatalf("text report missing other-path:\n%s", text)
	}
}
