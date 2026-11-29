package pull

import (
	"strings"
	"testing"
)

func baseManifest() Manifest {
	return Manifest{
		TimelineFPS: 24,
		Shots: []Shot{{
			ID: "SH010",
			Source: Source{
				File: "plate.mov", FPS: 24, StartFrame: 1001, FrameCount: 24,
			},
			Timeline: Timeline{StartFrame: 1001, EndFrame: 1024},
		}},
	}
}

func TestGenerateValidation(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Manifest)
		wantErr string
	}{
		{
			name: "timeline fps",
			mutate: func(m *Manifest) {
				m.TimelineFPS = 0
			},
			wantErr: "timeline_fps",
		},
		{
			name: "no shots",
			mutate: func(m *Manifest) {
				m.Shots = nil
			},
			wantErr: "at least one shot",
		},
		{
			name: "duplicate shot",
			mutate: func(m *Manifest) {
				m.Shots = append(m.Shots, m.Shots[0])
			},
			wantErr: "duplicated",
		},
		{
			name: "source too short",
			mutate: func(m *Manifest) {
				m.Shots[0].Source.FrameCount = 12
			},
			wantErr: "needs source through",
		},
		{
			name: "zero speed",
			mutate: func(m *Manifest) {
				m.Shots[0].SpeedCurve = []SpeedPoint{{Frame: 1001, Speed: 0}}
			},
			wantErr: "greater than zero",
		},
		{
			name: "marker without source",
			mutate: func(m *Manifest) {
				m.Shots[0].MustKeep = []MustKeep{{Label: "missing"}}
			},
			wantErr: "exactly one",
		},
		{
			name: "marker outside source",
			mutate: func(m *Manifest) {
				frame := int64(1000)
				m.Shots[0].MustKeep = []MustKeep{{SourceFrame: &frame}}
			},
			wantErr: "before source start",
		},
		{
			name: "marker outside shot",
			mutate: func(m *Manifest) {
				frame := int64(1025)
				m.Shots[0].Source.FrameCount = 48
				m.Shots[0].MustKeep = []MustKeep{{SourceFrame: &frame}}
			},
			wantErr: "mapped source range",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			manifest := baseManifest()
			test.mutate(&manifest)
			_, err := Generate(manifest)
			if err == nil {
				t.Fatal("expected an error")
			}
			if !strings.Contains(err.Error(), test.wantErr) {
				t.Fatalf("error %q does not contain %q", err, test.wantErr)
			}
		})
	}
}

func TestMarkerOffsetAndSeconds(t *testing.T) {
	offset := int64(11)
	seconds := 0.5
	manifest := baseManifest()
	manifest.Shots[0].MustKeep = []MustKeep{
		{SourceFrameOffset: &offset, Label: "offset"},
		{SourceSeconds: &seconds, Label: "seconds"},
	}
	report, err := Generate(manifest)
	if err != nil {
		t.Fatal(err)
	}
	keys := report.Shots[0].MustKeep
	if len(keys) != 2 || keys[0].SourceFrame != 1012 || keys[1].SourceFrame != 1013 {
		t.Fatalf("unexpected resolved keys: %+v", keys)
	}
}

func TestTimecodeAtMixedRates(t *testing.T) {
	tests := []struct {
		frame int64
		fps   float64
		want  string
	}{
		{1001, 24, "00:00:41:17"},
		{97, 48, "00:00:02:01"},
		{120, 120, "00:00:01:00"},
	}
	for _, test := range tests {
		if got := Timecode(test.frame, test.fps); got != test.want {
			t.Fatalf("Timecode(%d, %v) = %q, want %q", test.frame, test.fps, got, test.want)
		}
	}
}
