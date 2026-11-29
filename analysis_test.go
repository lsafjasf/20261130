package mixroute

import (
	"reflect"
	"testing"
)

func TestStableTopologicalEffectOrder(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "source", Kind: KindSource},
			{ID: "eq-a", Kind: KindEffect},
			{ID: "eq-b", Kind: KindEffect},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{
			{From: "source", To: "eq-b"},
			{From: "source", To: "eq-a"},
			{From: "eq-b", To: "master"},
			{From: "eq-a", To: "master"},
		},
	}); err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	got := graph.Analyze().ProcessingOrder
	want := []string{"eq-a", "eq-b"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ProcessingOrder = %#v, want %#v", got, want)
	}
}

func TestFindAllElementaryFeedbackLoops(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "a", Kind: KindEffect},
			{ID: "b", Kind: KindEffect},
			{ID: "c", Kind: KindEffect},
		},
		Sends: []Send{
			{From: "a", To: "b"},
			{From: "b", To: "a"},
			{From: "b", To: "c"},
			{From: "c", To: "b"},
		},
	}); err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	want := [][]string{
		{"a", "b", "a"},
		{"b", "c", "b"},
	}
	if got := graph.Analyze().FeedbackLoops; !reflect.DeepEqual(got, want) {
		t.Fatalf("FeedbackLoops = %#v, want %#v", got, want)
	}
}
