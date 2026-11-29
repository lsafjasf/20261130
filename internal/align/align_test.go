package align

import (
	"testing"
	"time"

	"slatematch/internal/model"
)

var base = time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)

func TestHighConfidenceAlignment(t *testing.T) {
	slates := []*model.SlateRow{{Line: 2, Scene: "1", Take: 1, Shot: "SH001", At: base, HasTime: true}}
	sounds := []*model.SoundRecord{{Line: 2, File: "SCN1_T01.wav", Scene: "1", Take: 1, At: base.Add(10 * time.Second), HasTime: true}}
	clips := []*model.CameraClip{{Line: 2, Clip: "C1.mxf", Shot: "SH001", Scene: "1", Take: 1, HasTake: true, At: base.Add(5 * time.Second), HasTime: true}}

	r := NewEngine(4*time.Minute).Run(slates, sounds, clips)
	if len(r.Alignments) != 1 {
		t.Fatalf("got %d alignments, want 1", len(r.Alignments))
	}
	a := r.Alignments[0]
	if a.Confidence != model.ConfidenceHigh || a.Status != model.StatusAligned {
		t.Fatalf("got %s/%s, want high/aligned; issues=%v", a.Confidence, a.Status, a.Issues)
	}
	if r.Summary.HighConfidence != 1 {
		t.Fatalf("summary high=%d want 1", r.Summary.HighConfidence)
	}
}

// A sound file whose time sits close to a *different* slate must stay
// on the slate named by its scene/take label. Time never overrides code.
func TestTimeProximityDoesNotOverrideLabels(t *testing.T) {
	slates := []*model.SlateRow{
		{Line: 2, Scene: "1", Take: 2, Shot: "SH002", At: base, HasTime: true},
		{Line: 3, Scene: "2", Take: 1, Shot: "SH004", At: base.Add(45 * time.Minute), HasTime: true},
	}
	sounds := []*model.SoundRecord{
		{Line: 2, File: "SCN2_T01.wav", Scene: "2", Take: 1, At: base.Add(2 * time.Minute), HasTime: true},
	}

	r := NewEngine(4*time.Minute).Run(slates, sounds, nil)
	var target *model.Alignment
	for _, a := range r.Alignments {
		if a.Scene == "2" && a.Take == 1 {
			target = a
		}
	}
	if target == nil {
		t.Fatal("scene 2 take 1 alignment missing")
	}
	if len(target.SoundIDs) != 1 || target.SoundIDs[0] != "SCN2_T01.wav" {
		t.Fatalf("labeled sound not retained on its code match: %v", target.SoundIDs)
	}
	if target.Confidence != model.ConfidenceReview {
		t.Fatalf("time mismatch must downgrade to review, got %s", target.Confidence)
	}
	if !hasIssue(target, "TIME_MISMATCH") {
		t.Fatalf("expected TIME_MISMATCH issue, got %v", target.Issues)
	}

	var other *model.Alignment
	for _, a := range r.Alignments {
		if a.Scene == "1" && a.Take == 2 {
			other = a
		}
	}
	if len(other.SoundIDs) != 0 {
		t.Fatalf("nearby-in-time sound must not be reassigned: %v", other.SoundIDs)
	}
	if !hasIssue(other, "MISSING_SOUND") {
		t.Fatalf("scene 1 take 2 should report missing sound, got %v", other.Issues)
	}
	if len(r.UnmatchedSound) != 0 {
		t.Fatalf("labeled sound was consumed by code match, unmatched=%v", r.UnmatchedSound)
	}
}

func TestDuplicateTakesAreGroupedAndQuarantined(t *testing.T) {
	slates := []*model.SlateRow{
		{Line: 2, Scene: "2", Take: 2, Shot: "SH005", At: base, HasTime: true},
		{Line: 3, Scene: "2", Take: 2, Shot: "SH005B", At: base.Add(6 * time.Minute), HasTime: true},
	}
	sounds := []*model.SoundRecord{
		{Line: 2, File: "SCN2_T02.wav", Scene: "2", Take: 2, At: base, HasTime: true},
		{Line: 3, File: "SCN2_T02_alt.wav", Scene: "2", Take: 2, At: base.Add(4 * time.Minute), HasTime: true},
	}

	r := NewEngine(4*time.Minute).Run(slates, sounds, nil)
	if len(r.Alignments) != 1 {
		t.Fatalf("duplicate slate rows must merge into one alignment, got %d", len(r.Alignments))
	}
	a := r.Alignments[0]
	if a.Status != model.StatusDuplicate || a.Confidence != model.ConfidenceReview {
		t.Fatalf("got %s/%s, want review/duplicate", a.Confidence, a.Status)
	}
	if len(a.SlateIDs) != 2 || len(a.SoundIDs) != 2 {
		t.Fatalf("all duplicate records must stay visible: slates=%v sounds=%v", a.SlateIDs, a.SoundIDs)
	}
	if len(r.DuplicateTakes) != 2 {
		t.Fatalf("want slate + sound duplicate groups, got %d", len(r.DuplicateTakes))
	}
}

func TestPickupAndMissingSound(t *testing.T) {
	slates := []*model.SlateRow{
		{Line: 2, Scene: "3", Take: 1, Shot: "SH006", At: base, HasTime: true},
		{Line: 3, Scene: "3", Take: 2, Shot: "SH007", At: base, Notes: "补拍 pickup", Pickup: true, HasTime: true},
	}
	sounds := []*model.SoundRecord{
		{Line: 2, File: "SCN3_T02_PU.wav", Scene: "3", Take: 2, At: base, HasTime: true, Pickup: true},
	}
	clips := []*model.CameraClip{
		{Line: 2, Clip: "C7.mxf", Shot: "SH007", Scene: "3", Take: 2, HasTake: true, At: base, HasTime: true, Pickup: true},
	}

	r := NewEngine(4*time.Minute).Run(slates, sounds, clips)
	if len(r.MissingSound) != 1 || r.MissingSound[0].Scene != "3" || r.MissingSound[0].Take != 1 {
		t.Fatalf("missing-sound list wrong: %+v", r.MissingSound)
	}
	if len(r.Pickups) != 1 || r.Pickups[0].AlignmentRef != "3/T2" {
		t.Fatalf("pickup list wrong: %+v", r.Pickups)
	}
	pickup := r.Alignments[1]
	if !pickup.Pickup || pickup.Confidence != model.ConfidenceHigh {
		t.Fatalf("clean pickup alignment should be high confidence, got %s", pickup.Confidence)
	}
	if r.Identities.Takes[1].Kind != "pickup" {
		t.Fatalf("take identity should be marked pickup, got %s", r.Identities.Takes[1].Kind)
	}
}

func TestShotTagConflictAndUntaggedOrphans(t *testing.T) {
	slates := []*model.SlateRow{
		{Line: 2, Scene: "1", Take: 1, Shot: "SH001", At: base, HasTime: true},
	}
	clips := []*model.CameraClip{
		{Line: 2, Clip: "C1.mxf", Shot: "SH001", Scene: "9", Take: 9, HasTake: true, At: base, HasTime: true},
		{Line: 3, Clip: "C2.mxf", Shot: "SH008", At: base, HasTime: true},
	}

	r := NewEngine(4*time.Minute).Run(slates, nil, clips)
	a := r.Alignments[0]
	if !hasIssue(a, "SHOT_TAG_CONFLICT") {
		t.Fatalf("expected SHOT_TAG_CONFLICT, got %v", a.Issues)
	}
	if len(a.ClipIDs) != 1 || a.ClipIDs[0] != "C1.mxf" {
		t.Fatalf("shot-id link should still attach clip: %v", a.ClipIDs)
	}
	if len(r.UnmatchedCamera) != 1 || r.UnmatchedCamera[0].ID() != "C2.mxf" {
		t.Fatalf("untagged clip should be unmatched: %+v", r.UnmatchedCamera)
	}
}

func TestThreeLayerIdentityCoverage(t *testing.T) {
	slates := []*model.SlateRow{{Line: 2, RawScene: "1a", Scene: "1A", Take: 1, Shot: "SH001", At: base, HasTime: true}}
	sounds := []*model.SoundRecord{{Line: 2, File: "SCN1A_T01.wav", RawScene: "1A", Scene: "1A", Take: 1, At: base, HasTime: true}}
	clips := []*model.CameraClip{
		{Line: 2, Clip: "A.mxf", Shot: "SH001", Camera: "A", Scene: "1A", Take: 1, HasTake: true, At: base, HasTime: true},
		{Line: 3, Clip: "B.mxf", Shot: "SH001", Camera: "B", Scene: "1A", Take: 1, HasTake: true, At: base, HasTime: true},
	}

	r := NewEngine(4*time.Minute).Run(slates, sounds, clips)
	sc := r.Identities.Scenes[0]
	if sc.Canonical != "1A" || !sc.HasSuffix || len(sc.Labels) != 3 {
		t.Fatalf("scene identity wrong: %+v", sc)
	}
	tk := r.Identities.Takes[0]
	if len(tk.SlateIDs) != 1 || len(tk.SoundFiles) != 1 {
		t.Fatalf("take identity wrong: %+v", tk)
	}
	sh := r.Identities.Shots[0]
	if len(sh.Clips) != 2 || !sh.HasTag || sh.LinkedScene != "1A" {
		t.Fatalf("shot identity wrong: %+v", sh)
	}
}

func hasIssue(a *model.Alignment, code string) bool {
	for _, is := range a.Issues {
		if is.Code == code {
			return true
		}
	}
	return false
}
