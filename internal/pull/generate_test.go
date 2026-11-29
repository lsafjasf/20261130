package pull

import (
	"math"
	"testing"
)

func TestGenerate24FPSExact(t *testing.T) {
	key := int64(1012)
	manifest := Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH010",
			Source: Source{
				File: "plate.mov", FPS: 24, StartFrame: 1001, FrameCount: 24,
			},
			Timeline: Timeline{StartFrame: 1001, EndFrame: 1024},
			MustKeep: []MustKeep{{SourceFrame: &key, Label: "door slam"}},
		}},
	}

	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	shot := report.Shots[0]
	if shot.Summary.EquivalentMappings != 24 || shot.Summary.NonEquivalentMappings != 0 {
		t.Fatalf("unexpected mapping summary: %+v", shot.Summary)
	}
	if shot.Summary.SourceFramesToPull != 24 {
		t.Fatalf("source frames to pull = %d, want 24", shot.Summary.SourceFramesToPull)
	}
	for i, row := range shot.Frames {
		if !row.Equivalent || row.SourceWindow.FrameCount != 1 {
			t.Fatalf("frame %d is not a one-to-one mapping: %+v", i, row)
		}
		if row.SourceFrame != int64(1001+i) {
			t.Fatalf("frame %d source = %d, want %d", i, row.SourceFrame, 1001+i)
		}
	}
	if !shot.MustKeep[0].Equivalent {
		t.Fatalf("key frame should land on a timeline frame: %+v", shot.MustKeep[0])
	}
}

func TestGenerate120FPSReportsCollapseAndKeys(t *testing.T) {
	nonEquivalentKey := int64(1007)
	equivalentKey := int64(1011)
	manifest := Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH020",
			Source: Source{
				File: "highspeed.mov", FPS: 120, StartFrame: 1001, FrameCount: 120,
			},
			Timeline: Timeline{StartFrame: 1001, EndFrame: 1024},
			MustKeep: []MustKeep{
				{SourceFrame: &nonEquivalentKey, Label: "impact"},
				{SourceFrame: &equivalentKey, Label: "landing"},
			},
		}},
	}

	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	shot := report.Shots[0]
	if shot.Summary.EquivalentMappings != 0 || shot.Summary.NonEquivalentMappings != 24 {
		t.Fatalf("unexpected mapping summary: %+v", shot.Summary)
	}
	if shot.Summary.SourceFramesToPull != 120 {
		t.Fatalf("source frames to pull = %d, want 120", shot.Summary.SourceFramesToPull)
	}
	if shot.Frames[0].SourceWindow.FrameCount != 5 {
		t.Fatalf("first window size = %d, want 5", shot.Frames[0].SourceWindow.FrameCount)
	}
	if shot.Frames[0].SourceWindow.StartInclusive != 1001 ||
		shot.Frames[0].SourceWindow.EndInclusive != 1005 {
		t.Fatalf("unexpected first window: %+v", shot.Frames[0].SourceWindow)
	}
	if shot.MustKeep[0].Equivalent {
		t.Fatalf("intermediate source key must be non-equivalent: %+v", shot.MustKeep[0])
	}
	if !shot.MustKeep[1].Equivalent {
		t.Fatalf("source key on a timeline boundary must be equivalent: %+v", shot.MustKeep[1])
	}
	if shot.Summary.MustKeepNonEquivalent != 1 || shot.Summary.MustKeepEquivalent != 1 {
		t.Fatalf("unexpected key summary: %+v", shot.Summary)
	}

	exactPullFrames := 0
	for _, frame := range shot.PullFrames {
		if frame.Equivalent {
			exactPullFrames++
		}
	}
	if exactPullFrames != 24 {
		t.Fatalf("exact pull frames = %d, want 24", exactPullFrames)
	}
}

func TestGenerateSlowMotion120FPSIsEquivalent(t *testing.T) {
	key := int64(1010)
	manifest := Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH030",
			Source: Source{
				File: "highspeed.mov", FPS: 120, StartFrame: 1001, FrameCount: 24,
			},
			Timeline: Timeline{StartFrame: 1001, EndFrame: 1024},
			SpeedCurve: []SpeedPoint{
				{Frame: 1001, Speed: 0.2},
			},
			MustKeep: []MustKeep{{SourceFrame: &key, Label: "smash"}},
		}},
	}

	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	shot := report.Shots[0]
	if shot.Summary.NonEquivalentMappings != 0 || shot.Summary.EquivalentMappings != 24 {
		t.Fatalf("unexpected mapping summary: %+v", shot.Summary)
	}
	if shot.Summary.SourceFramesToPull != 24 {
		t.Fatalf("source frames to pull = %d, want 24", shot.Summary.SourceFramesToPull)
	}
	if !shot.MustKeep[0].Equivalent {
		t.Fatalf("slow-motion key should be equivalent: %+v", shot.MustKeep[0])
	}
}

func TestCurveIntegrationAndExtrapolation(t *testing.T) {
	curve, err := NewCurve([]SpeedPoint{
		{Frame: 0, Speed: 1},
		{Frame: 24, Speed: 3},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := curve.Integral(0, 24); math.Abs(got-48) > 1e-9 {
		t.Fatalf("integral = %v, want 48", got)
	}
	if got := curve.Integral(0, 12); math.Abs(got-18) > 1e-9 {
		t.Fatalf("integral 0..12 = %v, want 18", got)
	}
	if got := curve.Integral(-4, 0); math.Abs(got-4) > 1e-9 {
		t.Fatalf("extrapolated integral = %v, want 4", got)
	}
	if got := curve.SpeedAt(36); got != 3 {
		t.Fatalf("extrapolated speed = %v, want 3", got)
	}
}

func TestVariableSpeedMapping(t *testing.T) {
	keyEarly := int64(2014)
	keyExact := int64(2060)
	manifest := Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH020",
			Source: Source{
				File: "plate.mov", FPS: 48, StartFrame: 2001, FrameCount: 72,
			},
			Timeline: Timeline{StartFrame: 2001, EndFrame: 2048},
			SpeedCurve: []SpeedPoint{
				{Frame: 2001, Speed: 1},
				{Frame: 2025, Speed: 0.5},
				{Frame: 2049, Speed: 0.5},
			},
			MustKeep: []MustKeep{
				{SourceFrame: &keyEarly, Label: "blade"},
				{SourceFrame: &keyExact, Label: "spark"},
			},
		}},
	}

	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	shot := report.Shots[0]
	if shot.Summary.SourceFramesToPull != 60 {
		t.Fatalf("source frames to pull = %d, want 60", shot.Summary.SourceFramesToPull)
	}
	if shot.MustKeep[0].Equivalent {
		t.Fatalf("early key should be between timeline frames: %+v", shot.MustKeep[0])
	}
	if !shot.MustKeep[1].Equivalent {
		t.Fatalf("end key should be exact: %+v", shot.MustKeep[1])
	}
	if math.Abs(shot.MustKeep[0].TimelinePosition-2008.0121969361617) > 1e-9 {
		t.Fatalf("early key timeline position = %v", shot.MustKeep[0].TimelinePosition)
	}
}

func TestKeySelectedMidSourceFrame(t *testing.T) {
	sampledMid := int64(1002)
	skipped := int64(1003)
	manifest := Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH040",
			Source: Source{
				File: "plate.mov", FPS: 24, StartFrame: 1001, FrameCount: 36,
			},
			Timeline: Timeline{StartFrame: 1001, EndFrame: 1024},
			SpeedCurve: []SpeedPoint{
				{Frame: 1001, Speed: 1.5},
			},
			MustKeep: []MustKeep{
				{SourceFrame: &sampledMid, Label: "sampled"},
				{SourceFrame: &skipped, Label: "skipped"},
			},
		}},
	}

	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	keys := report.Shots[0].MustKeep
	if !keys[0].Equivalent || !keys[0].Selected || keys[0].ExactBoundary {
		t.Fatalf("mid-frame key status is wrong: %+v", keys[0])
	}
	if keys[0].SelectionStatus != "sampled_mid_frame" {
		t.Fatalf("selection status = %q", keys[0].SelectionStatus)
	}
	if keys[1].Equivalent || keys[1].Selected || keys[1].ExactBoundary {
		t.Fatalf("skipped key status is wrong: %+v", keys[1])
	}
	if report.Shots[0].Summary.MustKeepSampledMid != 1 ||
		report.Shots[0].Summary.MustKeepNonEquivalent != 1 {
		t.Fatalf("unexpected key summary: %+v", report.Shots[0].Summary)
	}
}
