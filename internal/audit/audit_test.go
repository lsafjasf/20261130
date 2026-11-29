package audit

import (
	"os"
	"strings"
	"testing"
)

func TestExampleFindsFlattenAsEarliestIrreversibleMerge(t *testing.T) {
	f, err := os.Open("../../examples/shot-flattened.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	m, err := ReadManifest(f)
	if err != nil {
		t.Fatal(err)
	}
	r, err := Analyze(m)
	if err != nil {
		t.Fatal(err)
	}

	if r.EarliestIrreversibleMerge == nil {
		t.Fatal("expected an irreversible merge")
	}
	got := r.EarliestIrreversibleMerge
	if got.FromStage != "precomp" || got.ToStage != "flatten" {
		t.Fatalf("earliest merge = %s -> %s, want precomp -> flatten", got.FromStage, got.ToStage)
	}
	if r.Summary.MergeCount != 1 {
		t.Fatalf("merge count = %d, want 1", r.Summary.MergeCount)
	}
	if !r.Summary.SilentLoss || !r.Summary.Irreversible {
		t.Fatalf("summary silent=%v irreversible=%v, want both true", r.Summary.SilentLoss, r.Summary.Irreversible)
	}
	if len(got.Lost.Masks) != 4 || len(got.Lost.Stabilizers) != 1 || len(got.Lost.Effects) != 5 {
		t.Fatalf("lost masks/stab/effects = %d/%d/%d, want 4/1/5",
			len(got.Lost.Masks), len(got.Lost.Stabilizers), len(got.Lost.Effects))
	}
	if got.Lost.Unrecoverable != 7 {
		t.Fatalf("unrecoverable = %d, want 7", got.Lost.Unrecoverable)
	}
	if got.Render.Status != "identical" {
		t.Fatalf("render status = %q, want identical", got.Render.Status)
	}
	if r.Transitions[0].Verdict != VerdictSourceRebindOnly {
		t.Fatalf("precomp verdict = %q, want %q", r.Transitions[0].Verdict, VerdictSourceRebindOnly)
	}
	if r.Transitions[0].Lost.ParameterCount != 0 {
		t.Fatalf("precomp changed %d parameters, want 0", r.Transitions[0].Lost.ParameterCount)
	}
	if len(r.Transitions[1].LayerStack.FlattenedFrom) != 1 {
		t.Fatalf("flatten transition should show one explicit merge, got %v", r.Transitions[1].LayerStack.FlattenedFrom)
	}
	if len(r.Transitions[2].LayerStack.FlattenedFrom) != 0 {
		t.Fatalf("export transition should not re-count a carried flatten marker: %v", r.Transitions[2].LayerStack.FlattenedFrom)
	}
	if !r.Paths.Preserve.Available || r.Paths.Preserve.Complete {
		t.Fatalf("preserve available=%v complete=%v, want partial", r.Paths.Preserve.Available, r.Paths.Preserve.Complete)
	}
	if !r.Paths.Redo.Available || !r.Paths.Redo.Complete {
		t.Fatalf("redo available=%v complete=%v, want complete", r.Paths.Redo.Available, r.Paths.Redo.Complete)
	}
	text := FormatText(r)
	if !strings.Contains(text, "最早不可逆合并点") || !strings.Contains(text, "precomp -> flatten") {
		t.Fatalf("text report does not name the merge:\n%s", text)
	}
}

func TestPreservedProjectMakesMergeRecoverable(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original"), testSource("flat", "flattened_render")}
	original := []Layer{testLayer("bg", "plate", false), testLayer("hero", "plate", true)}
	m.Stages = []Stage{
		{
			ID: "original", Operation: "import", Layers: original, Render: testRender("render-a"),
			Preserved: &Preserved{Project: true, Path: "autosave/original.nk", SHA256: "1234"},
		},
		{ID: "flatten", Operation: "flatten", Layers: []Layer{{ID: "flat", Source: "flat", FlattenedFrom: []string{"bg", "hero"}}}, Render: testRender("render-a")},
	}
	r := mustAnalyze(t, m)

	if r.EarliestIrreversibleMerge != nil || r.EarliestIrreversibleLoss != nil {
		t.Fatal("preserved project should prevent an irreversible finding")
	}
	if r.Transitions[0].Verdict != VerdictLossRecoverable {
		t.Fatalf("verdict = %q, want %q", r.Transitions[0].Verdict, VerdictLossRecoverable)
	}
	if r.Transitions[0].Lost.Unrecoverable != 0 {
		t.Fatalf("unrecoverable = %d, want 0", r.Transitions[0].Lost.Unrecoverable)
	}
	if !r.Paths.Preserve.Available || !r.Paths.Preserve.Complete {
		t.Fatalf("preserve available=%v complete=%v, want true/true", r.Paths.Preserve.Available, r.Paths.Preserve.Complete)
	}
	if !hasAction(r.Paths.Preserve.Steps, "open_preserved_project") {
		t.Fatal("preserve path should open the preserved project")
	}
}

func TestLaterStageRestorationMakesLossRecoverable(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original"), testSource("flat", "flattened_render")}
	original := []Layer{testLayer("bg", "plate", false), testLayer("hero", "plate", true)}
	m.Stages = []Stage{
		{ID: "original", Operation: "import", Layers: original, Render: testRender("render-a")},
		{ID: "flatten", Operation: "flatten", Layers: []Layer{{ID: "flat", Source: "flat", FlattenedFrom: []string{"bg", "hero"}}}, Render: testRender("render-a")},
		{ID: "restore", Operation: "restore", Layers: original, Render: testRender("render-a")},
	}
	r := mustAnalyze(t, m)

	if r.EarliestIrreversibleMerge != nil {
		t.Fatal("a later restored stage should prevent an irreversible merge verdict")
	}
	first := r.Transitions[0]
	if first.Verdict != VerdictLossRecoverable || first.Lost.Unrecoverable != 0 {
		t.Fatalf("verdict=%q unrecoverable=%d, want recoverable/0", first.Verdict, first.Lost.Unrecoverable)
	}
	for _, ref := range append(append([]RecordRef(nil), first.Lost.Masks...), first.Lost.Stabilizers...) {
		if !strings.HasPrefix(ref.RecoveredBy, "later-stage:") {
			t.Fatalf("%s recovered by %q, want later-stage", recordLabel(ref), ref.RecoveredBy)
		}
	}
}

func TestSourceRebindAloneIsNotIrreversible(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original"), testSource("pre", "pre_render")}
	layer := testLayer("hero", "plate", true)
	rebound := layer
	rebound.Source = "pre"
	m.Stages = []Stage{
		{ID: "original", Operation: "import", Layers: []Layer{layer}, Render: testRender("render-a")},
		{ID: "precomp", Operation: "precomp", Layers: []Layer{rebound}, Render: testRender("render-a")},
	}
	r := mustAnalyze(t, m)
	tr := r.Transitions[0]

	if tr.Merge.Detected {
		t.Fatal("same layer count with a source swap must not be called a merge")
	}
	if tr.Verdict != VerdictSourceRebindOnly || tr.Lost.ParameterCount != 0 {
		t.Fatalf("verdict=%q parameters=%d, want source rebind only", tr.Verdict, tr.Lost.ParameterCount)
	}
	if r.Summary.Irreversible || r.EarliestIrreversibleMerge != nil {
		t.Fatal("source rebind should not be irreversible")
	}
	if len(tr.Sources.NewIntermediates) != 1 || tr.Sources.NewIntermediates[0].ID != "pre" {
		t.Fatalf("new intermediates = %+v, want pre", tr.Sources.NewIntermediates)
	}
}

func TestModifiedMaskIsStructuralChangeNotLoss(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original")}
	layer := testLayer("hero", "plate", true)
	changed := layer
	changed.Masks = []Mask{{
		ID:      layer.Masks[0].ID,
		Kind:    "bezier",
		Points:  [][]float64{{0, 0}, {2, 0}, {1, 1}},
		Feather: layer.Masks[0].Feather,
	}}
	m.Stages = []Stage{
		{ID: "original", Operation: "import", Layers: []Layer{layer}, Render: testRender("render-a")},
		{ID: "tweak", Operation: "roto_tweak", Layers: []Layer{changed}, Render: testRender("render-a")},
	}
	r := mustAnalyze(t, m)
	tr := r.Transitions[0]

	if tr.Lost.ParameterCount != 0 || len(tr.Lost.Modified) != 1 {
		t.Fatalf("lost=%d modified=%d, want 0/1", tr.Lost.ParameterCount, len(tr.Lost.Modified))
	}
	if tr.Verdict != VerdictStructuralChangeOnly {
		t.Fatalf("verdict = %q, want %q", tr.Verdict, VerdictStructuralChangeOnly)
	}
	if r.Summary.Irreversible {
		t.Fatal("a parameter modification is not an irreversible loss")
	}
}

func TestRenderThresholdControlsVisualEquivalence(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original")}
	layer := testLayer("hero", "plate", true)
	m.Stages = []Stage{
		{ID: "original", Operation: "import", Layers: []Layer{layer}, Render: testRender("render-a")},
		{
			ID: "export", Operation: "export", Layers: []Layer{layer},
			Render: &Render{
				SHA256: "render-b", FrameHashes: []string{"different"},
				ComparedTo: "original", Verdict: "visually_equivalent",
				MAE: floatPtr(0.001), ChangedFraction: floatPtr(0.002),
			},
		},
	}
	r := mustAnalyze(t, m)
	if r.Transitions[0].Render.Status != "visually_equivalent" {
		t.Fatalf("status = %q, want visually_equivalent", r.Transitions[0].Render.Status)
	}
	m.Threshold = Threshold{MAE: 0.0001, ChangedFraction: 0.0001}
	r = mustAnalyze(t, m)
	if r.Transitions[0].Render.Status != "changed" {
		t.Fatalf("status = %q, want changed after tightening thresholds", r.Transitions[0].Render.Status)
	}
}

func baseManifest() *Manifest {
	return &Manifest{
		Version: 1,
		Shot:    Shot{ID: "SH001", StartFrame: 1, EndFrame: 10, FrameRate: "24"},
	}
}

func testSource(id, kind string) Source {
	return Source{ID: id, Path: "media/" + id + ".mxf", Kind: kind, SHA256: strings.Repeat("a", 64)}
}

func testLayer(id, source string, withStabilizer bool) Layer {
	l := Layer{
		ID:     id,
		Source: source,
		Masks: []Mask{{
			ID:      "mask_" + id,
			Kind:    "bezier",
			Points:  [][]float64{{0, 0}, {1, 0}, {1, 1}},
			Feather: 3,
		}},
		Effects: []Effect{{ID: "effect_" + id, Type: "grade", Params: map[string]any{"gain": 1.1}}},
	}
	if withStabilizer {
		l.Stabilizer = &Stabilizer{Enabled: true, Method: "tracker_2d", TrackingDataSHA256: "track"}
	}
	return l
}

func testRender(sha string) *Render {
	return &Render{SHA256: sha, FrameHashes: []string{"f1", "f2"}}
}

func floatPtr(v float64) *float64 { return &v }

func mustAnalyze(t *testing.T, m *Manifest) *Report {
	t.Helper()
	r, err := Analyze(m)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func hasAction(steps []PathStep, action string) bool {
	for _, step := range steps {
		if step.Action == action {
			return true
		}
	}
	return false
}
