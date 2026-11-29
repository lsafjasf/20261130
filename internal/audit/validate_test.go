package audit

import (
	"strings"
	"testing"
)

func TestValidationRejectsDuplicateStageIDs(t *testing.T) {
	m := baseManifest()
	m.Stages = []Stage{
		{ID: "same", Operation: "import", Layers: []Layer{{ID: "a"}}},
		{ID: "same", Operation: "flatten", Layers: []Layer{{ID: "b"}}},
	}
	_, err := Analyze(m)
	if err == nil || !strings.Contains(err.Error(), "duplicate stage id") {
		t.Fatalf("error = %v, want duplicate stage id", err)
	}
}

func TestValidationRejectsDuplicateSourceIDs(t *testing.T) {
	m := baseManifest()
	m.Sources = []Source{testSource("plate", "camera_original"), testSource("plate", "pre_render")}
	m.Stages = []Stage{{ID: "original", Operation: "import", Layers: []Layer{{ID: "a", Source: "plate"}}}}
	_, err := Analyze(m)
	if err == nil || !strings.Contains(err.Error(), "duplicate source id") {
		t.Fatalf("error = %v, want duplicate source id", err)
	}
}

func TestUnknownSourceIsWarningNotHardFailure(t *testing.T) {
	m := baseManifest()
	m.Stages = []Stage{{ID: "original", Operation: "import", Layers: []Layer{{ID: "a", Source: "missing"}}}}
	r, err := Analyze(m)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, w := range r.Warnings {
		if strings.Contains(w, "unknown source") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want unknown source warning", r.Warnings)
	}
}

func TestValidationRejectsBackwardsShotRange(t *testing.T) {
	m := baseManifest()
	m.Shot.StartFrame = 100
	m.Shot.EndFrame = 50
	m.Stages = []Stage{{ID: "original", Operation: "import", Layers: []Layer{{ID: "a"}}}}
	_, err := Analyze(m)
	if err == nil || !strings.Contains(err.Error(), "before shot.start_frame") {
		t.Fatalf("error = %v, want backwards range", err)
	}
}

func TestReadManifestRejectsTrailingJSON(t *testing.T) {
	_, err := ReadManifest(strings.NewReader(`{"stages":[]} {"extra":true}`))
	if err == nil || !strings.Contains(err.Error(), "trailing JSON") {
		t.Fatalf("error = %v, want trailing JSON rejection", err)
	}
}

func TestReadManifestRejectsMalformedJSON(t *testing.T) {
	_, err := ReadManifest(strings.NewReader(`{"stages":`))
	if err == nil {
		t.Fatal("expected malformed JSON error")
	}
}
