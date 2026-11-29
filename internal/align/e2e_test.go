package align

import (
	"testing"
	"time"

	"slatematch/internal/model"
	"slatematch/internal/parse"
)

func TestEndToEndOnSampleData(t *testing.T) {
	slates, sounds, clips, err := parse.LoadAll("../../testdata/slate.csv",
		"../../testdata/sound.csv", "../../testdata/camera.csv")
	if err != nil {
		t.Fatal(err)
	}
	r := NewEngine(4*time.Minute).Run(slates, sounds, clips)

	want := model.Summary{
		SlateRows:       9,
		SoundRecords:    8,
		CameraClips:     11,
		HighConfidence:  4,
		Review:          4,
		DuplicateGroups: 2,
		Pickups:         1,
		MissingSound:    2,
		UnmatchedSound:  1,
		UnmatchedCamera: 2,
	}
	if r.Summary != want {
		t.Fatalf("summary mismatch:\n got %+v\nwant %+v", r.Summary, want)
	}

	// Time trap: SCN2_T01.wav stays on scene 2 take 1 even though it
	// is only ~2.5 minutes from the scene 1 take 2 slate.
	for _, a := range r.Alignments {
		if a.Scene == "2" && a.Take == 1 {
			if len(a.SoundIDs) != 1 || a.SoundIDs[0] != "SCN2_T01.wav" {
				t.Fatalf("time trap broke code matching: %v", a.SoundIDs)
			}
		}
	}

	if len(r.Pickups) != 1 || r.Pickups[0].AlignmentRef != "3/T2" {
		t.Fatalf("pickup section wrong: %+v", r.Pickups)
	}
	if len(r.MissingSound) != 2 {
		t.Fatalf("missing sound section wrong: %+v", r.MissingSound)
	}
	if len(r.Identities.Scenes) != 6 || len(r.Identities.Takes) != 9 || len(r.Identities.Shots) != 10 {
		t.Fatalf("identity layers wrong: %d scenes, %d takes, %d shots",
			len(r.Identities.Scenes), len(r.Identities.Takes), len(r.Identities.Shots))
	}
}
