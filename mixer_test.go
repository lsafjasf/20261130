package vca

import (
	"errors"
	"math"
	"testing"
)

func TestMixerComposesEachFaderExactlyOnce(t *testing.T) {
	mixer := newTestMixer(t)

	if err := mixer.Apply(GainUpdate{
		Channels: map[ChannelID]float64{
			"dialogue": 0.5,
			"music":    0.7,
			"effects":  0.6,
		},
		VCAs: map[GroupID]float64{
			"dialogue-vca": 0.8,
			"effects-vca":  0.9,
			"all-vca":      0.9,
		},
	}); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	frame := mixer.Gains()
	assertGain(t, "dialogue channel", frame.Channels["dialogue"], 0.5*0.8*0.9)
	assertGain(t, "music channel", frame.Channels["music"], 0.7*0.9)
	assertGain(t, "effects channel", frame.Channels["effects"], 0.6*0.9*0.9)
	assertGain(t, "dialogue VCA", frame.VCAs["dialogue-vca"], 0.8*0.9)
	assertGain(t, "all VCA", frame.VCAs["all-vca"], 0.9)
}

func TestMixerNestedDiamondDoesNotRepeatAncestorGain(t *testing.T) {
	builder := NewBuilder()
	for _, group := range []GroupID{"master", "left", "right", "leaf"} {
		mustBuild(t, builder.AddVCA(group))
	}
	mustBuild(t, builder.AddChannel("dialogue"))
	mustBuild(t, builder.AssignVCA("master", "left"))
	mustBuild(t, builder.AssignVCA("master", "right"))
	mustBuild(t, builder.AssignVCA("left", "leaf"))
	mustBuild(t, builder.AssignVCA("right", "leaf"))
	mustBuild(t, builder.AssignChannel("leaf", "dialogue"))

	snapshot, err := builder.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}
	mixer, err := NewMixer(snapshot)
	if err != nil {
		t.Fatalf("NewMixer() error = %v", err)
	}

	var update GainUpdate
	update.Channels = map[ChannelID]float64{"dialogue": 0.8}
	update.VCAs = map[GroupID]float64{
		"master": 0.5,
		"left":   0.5,
		"right":  0.5,
		"leaf":   0.5,
	}
	if err := mixer.Apply(update); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	frame := mixer.Gains()
	assertGain(t, "diamond channel", frame.Channels["dialogue"], 0.8*math.Pow(0.5, 4))
	assertGain(t, "leaf VCA", frame.VCAs["leaf"], math.Pow(0.5, 4))
	assertGain(t, "left VCA", frame.VCAs["left"], 0.25)
	assertGain(t, "master VCA", frame.VCAs["master"], 0.5)
}

func TestProcessSamplesIsAtomicPerSample(t *testing.T) {
	mixer := newTestMixer(t)
	updates := []GainUpdate{
		{
			Channels: map[ChannelID]float64{"dialogue": 0.5},
			VCAs:     map[GroupID]float64{"dialogue-vca": 0.8},
		},
		{
			Channels: map[ChannelID]float64{"dialogue": 0.25},
			VCAs:     map[GroupID]float64{"dialogue-vca": 0.5},
		},
	}

	frames, err := mixer.ProcessSamples(updates)
	if err != nil {
		t.Fatalf("ProcessSamples() error = %v", err)
	}
	if len(frames) != 2 {
		t.Fatalf("len(frames) = %d, want 2", len(frames))
	}
	assertGain(t, "sample 0", frames[0].Channels["dialogue"], 0.5*0.8)
	assertGain(t, "sample 1", frames[1].Channels["dialogue"], 0.25*0.5)
}

func TestInvalidUpdateDoesNotPartiallyCommit(t *testing.T) {
	mixer := newTestMixer(t)
	mustBuild(t, mixer.SetChannelFader("dialogue", 0.75))

	update := GainUpdate{
		Channels: map[ChannelID]float64{
			"dialogue": 0.1,
			"music":    -1,
		},
		VCAs: map[GroupID]float64{"all-vca": 0.2},
	}
	if err := mixer.Apply(update); !errors.Is(err, ErrInvalidGain) {
		t.Fatalf("Apply() error = %v, want ErrInvalidGain", err)
	}

	frame := mixer.Gains()
	assertGain(t, "dialogue after rejected update", frame.Channels["dialogue"], 0.75)
	assertGain(t, "all VCA after rejected update", frame.VCAs["all-vca"], 1)

	for _, gain := range []float64{math.NaN(), math.Inf(1), math.Inf(-1), -0.1} {
		if err := mixer.SetVCAFader("all-vca", gain); !errors.Is(err, ErrInvalidGain) {
			t.Fatalf("SetVCAFader(%v) error = %v, want ErrInvalidGain", gain, err)
		}
	}
	if err := mixer.SetChannelFader("missing", 1); !errors.Is(err, ErrUnknownChannel) {
		t.Fatalf("SetChannelFader(missing) error = %v, want ErrUnknownChannel", err)
	}
}

func TestProcessSampleRejectsInvalidUpdate(t *testing.T) {
	mixer := newTestMixer(t)
	update := GainUpdate{VCAs: map[GroupID]float64{"missing": 1}}
	frame, err := mixer.ProcessSample(&update)
	if !errors.Is(err, ErrUnknownVCA) {
		t.Fatalf("ProcessSample() error = %v, want ErrUnknownVCA", err)
	}
	if frame.Channels != nil || frame.VCAs != nil {
		t.Fatalf("ProcessSample() frame = %+v, want zero frame on error", frame)
	}
}

func newTestMixer(t *testing.T) *Mixer {
	t.Helper()
	builder := NewBuilder()
	for _, group := range []GroupID{"all-vca", "dialogue-vca", "effects-vca"} {
		mustBuild(t, builder.AddVCA(group))
	}
	for _, channel := range []ChannelID{"dialogue", "music", "effects"} {
		mustBuild(t, builder.AddChannel(channel))
	}
	mustBuild(t, builder.AssignVCA("all-vca", "dialogue-vca"))
	mustBuild(t, builder.AssignVCA("all-vca", "effects-vca"))
	mustBuild(t, builder.AssignChannel("dialogue-vca", "dialogue"))
	mustBuild(t, builder.AssignChannel("effects-vca", "effects"))
	for _, channel := range []ChannelID{"dialogue", "music", "effects"} {
		mustBuild(t, builder.AssignChannel("all-vca", channel))
	}

	snapshot, err := builder.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}
	mixer, err := NewMixer(snapshot)
	if err != nil {
		t.Fatalf("NewMixer() error = %v", err)
	}
	return mixer
}

func assertGain(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("%s gain = %.15f, want %.15f", name, got, want)
	}
}
