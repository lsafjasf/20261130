package report

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"focusaudit/internal/align"
	"focusaudit/internal/detect"
	"focusaudit/internal/focusio"
	"focusaudit/internal/testdata"
)

func TestDistanceMarshalJSON(t *testing.T) {
	cases := []struct {
		distance Distance
		want     string
	}{
		{Distance{Value: 2.5, Set: true}, "2.5"},
		{Distance{Value: math.Inf(1), Set: true}, `"Infinity"`},
		{Distance{}, "null"},
	}
	for _, tc := range cases {
		encoded, err := json.Marshal(tc.distance)
		if err != nil {
			t.Fatalf("marshal error: %v", err)
		}
		if string(encoded) != tc.want {
			t.Fatalf("got %s, want %s", encoded, tc.want)
		}
	}
}

func TestBuildPreservesUnmappedPull(t *testing.T) {
	pulls := []focusio.PullEvent{
		testdata.Pull("LATE", 99.0, 1.0, math.Inf(1)),
	}
	frames := []focusio.Frame{testdata.Frame(0, 1)}
	alignment, err := align.Align(pulls, frames, align.Config{MaxGapSeconds: 0.05})
	if err != nil {
		t.Fatalf("Align error: %v", err)
	}
	spec := testdata.SampleLensSpec()
	detection, err := detect.Run(pulls, frames, spec, alignment, detect.Config{MaxLagFrames: 2})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}

	output := Build(spec.Name, alignment.Frames, alignment, detection, 0.05, 2)
	if output.Summary.UnmappedPulls != 1 || len(output.UnmappedPulls) != 1 {
		t.Fatalf("unmapped pull not preserved: %+v", output.Summary)
	}
	if output.UnmappedPulls[0].Reason != align.ReasonOutsideRange {
		t.Fatalf("unexpected reason: %s", output.UnmappedPulls[0].Reason)
	}

	var buffer bytes.Buffer
	if err := WriteJSON(output, &buffer); err != nil {
		t.Fatalf("WriteJSON error: %v", err)
	}
	if !strings.Contains(buffer.String(), `"Infinity"`) {
		t.Fatalf("infinity distance not encoded as string: %s", buffer.String())
	}

	buffer.Reset()
	WriteText(output, &buffer)
	if !strings.Contains(buffer.String(), "UNMAPPED") {
		t.Fatalf("text report missing unmapped section: %s", buffer.String())
	}
}
