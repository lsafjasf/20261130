package cdlscope

import (
	"strings"
	"testing"
)

func TestReadManifestDefaultsOmittedGradeValues(t *testing.T) {
	input := `{
		"cdls": [{
			"id": "identity",
			"scopes": [{"scene": "S01", "sourceId": "CAM_A"}]
		}],
		"shots": [{"id": "clip-001", "scene": "S01", "sourceId": "CAM_A"}]
	}`

	manifest, err := ReadManifest(strings.NewReader(input))
	if err != nil {
		t.Fatalf("ReadManifest() error = %v", err)
	}
	cdl := manifest.CDLs[0]
	if cdl.Slope != (RGB{1, 1, 1}) || cdl.Power != (RGB{1, 1, 1}) || cdl.Saturation != 1 {
		t.Fatalf("defaults = slope %v power %v saturation %v", cdl.Slope, cdl.Power, cdl.Saturation)
	}
	if _, err := cdl.Apply(RGB{0.1, 0.2, 0.3}); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}
}

func TestReadManifestRejectsUnknownFields(t *testing.T) {
	input := `{
		"cdls": [],
		"shots": [],
		"applyGlobally": true
	}`

	_, err := ReadManifest(strings.NewReader(input))
	if err == nil {
		t.Fatal("ReadManifest() error = nil, want unknown field error")
	}
}
