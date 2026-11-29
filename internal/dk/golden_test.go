package dk

import (
	"bytes"
	"os"
	"testing"
)

func TestGoldenArtifacts(t *testing.T) {
	input, err := os.ReadFile("../../artifacts/run/raw-frames.json")
	if err != nil {
		t.Skip("golden artifacts are not present")
	}
	report, err := Load(bytes.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		mode Mode
		file string
	}{
		{name: "raw", mode: Raw, file: "../../artifacts/run/raw-frames.json"},
		{name: "aligned", mode: Aligned, file: "../../artifacts/run/aligned-frames.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want, err := os.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := WriteJSON(&got, AnalyzeWithOptions(report, DefaultOptions(tc.mode))); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatal("diagnostic output differs from golden artifact")
			}
		})
	}
}
