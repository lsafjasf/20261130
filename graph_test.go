package vca

import (
	"errors"
	"reflect"
	"testing"
)

func TestSnapshotIndexesMembershipsWithoutDuplicates(t *testing.T) {
	builder := NewBuilder()
	mustBuild(t, builder.AddVCA("dialogue-vca"))
	mustBuild(t, builder.AddVCA("all-vca"))
	mustBuild(t, builder.AddChannel("dialogue"))
	mustBuild(t, builder.AddChannel("music"))
	mustBuild(t, builder.AddChannel("effects"))

	mustBuild(t, builder.AssignChannel("dialogue-vca", "dialogue"))
	mustBuild(t, builder.AssignChannel("all-vca", "dialogue"))
	mustBuild(t, builder.AssignChannel("all-vca", "dialogue"))
	mustBuild(t, builder.AssignChannel("all-vca", "music"))
	mustBuild(t, builder.AssignChannel("all-vca", "effects"))

	snapshot, err := builder.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot() error = %v", err)
	}

	wantControlling := []GroupID{"all-vca", "dialogue-vca"}
	if got := snapshot.ControllingVCAs("dialogue"); !reflect.DeepEqual(got, wantControlling) {
		t.Fatalf("ControllingVCAs(dialogue) = %v, want %v", got, wantControlling)
	}

	wantChannels := []ChannelID{"dialogue", "effects", "music"}
	if got := snapshot.ChannelsForVCA("all-vca"); !reflect.DeepEqual(got, wantChannels) {
		t.Fatalf("ChannelsForVCA(all-vca) = %v, want %v", got, wantChannels)
	}

	wantMembers := []Member{
		ChannelMember("dialogue"),
		ChannelMember("effects"),
		ChannelMember("music"),
	}
	if got := snapshot.DirectMembers("all-vca"); !reflect.DeepEqual(got, wantMembers) {
		t.Fatalf("DirectMembers(all-vca) = %v, want %v", got, wantMembers)
	}

	groups := snapshot.VCAIDs()
	groups[0] = "mutated"
	if got := snapshot.VCAIDs()[0]; got != "all-vca" {
		t.Fatalf("VCAIDs returned shared storage, got first ID %q", got)
	}
}

func TestNestedDiamondIndexesEveryAncestorOnce(t *testing.T) {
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

	want := []GroupID{"leaf", "left", "master", "right"}
	if got := snapshot.ControllingVCAs("dialogue"); !reflect.DeepEqual(got, want) {
		t.Fatalf("ControllingVCAs(dialogue) = %v, want %v", got, want)
	}
	for _, group := range want {
		got := snapshot.ChannelsForVCA(group)
		if !reflect.DeepEqual(got, []ChannelID{"dialogue"}) {
			t.Fatalf("ChannelsForVCA(%q) = %v, want [dialogue]", group, got)
		}
	}
}

func TestSnapshotDetectsCycles(t *testing.T) {
	tests := []struct {
		name   string
		edges  [][2]GroupID
		groups []GroupID
		want   []GroupID
	}{
		{
			name:   "self loop",
			groups: []GroupID{"a"},
			edges:  [][2]GroupID{{"a", "a"}},
			want:   []GroupID{"a", "a"},
		},
		{
			name:   "multi group loop",
			groups: []GroupID{"a", "b", "c"},
			edges:  [][2]GroupID{{"a", "b"}, {"b", "c"}, {"c", "a"}},
			want:   []GroupID{"a", "b", "c", "a"},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			builder := NewBuilder()
			for _, group := range test.groups {
				mustBuild(t, builder.AddVCA(group))
			}
			for _, edge := range test.edges {
				mustBuild(t, builder.AssignVCA(edge[0], edge[1]))
			}

			snapshot, err := builder.Snapshot()
			if snapshot != nil {
				t.Fatal("Snapshot() returned a topology for a cyclic graph")
			}
			if !errors.Is(err, ErrCycle) {
				t.Fatalf("Snapshot() error = %v, want ErrCycle", err)
			}
			var cycleErr *CycleError
			if !errors.As(err, &cycleErr) {
				t.Fatalf("Snapshot() error type = %T, want *CycleError", err)
			}
			if !reflect.DeepEqual(cycleErr.Path, test.want) {
				t.Fatalf("cycle path = %v, want %v", cycleErr.Path, test.want)
			}
		})
	}
}

func TestBuilderRejectsUnknownAndDuplicateIDs(t *testing.T) {
	builder := NewBuilder()
	mustBuild(t, builder.AddVCA("a"))
	mustBuild(t, builder.AddChannel("dialogue"))

	if err := builder.AddVCA("a"); !errors.Is(err, ErrDuplicateID) {
		t.Fatalf("duplicate AddVCA() error = %v, want ErrDuplicateID", err)
	}
	if err := builder.AddChannel(""); !errors.Is(err, ErrInvalidID) {
		t.Fatalf("empty AddChannel() error = %v, want ErrInvalidID", err)
	}
	if err := builder.AssignChannel("missing", "dialogue"); !errors.Is(err, ErrUnknownVCA) {
		t.Fatalf("AssignChannel() error = %v, want ErrUnknownVCA", err)
	}
	if err := builder.AssignVCA("a", "missing"); !errors.Is(err, ErrUnknownVCA) {
		t.Fatalf("AssignVCA() error = %v, want ErrUnknownVCA", err)
	}
}

func mustBuild(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("build topology: %v", err)
	}
}
