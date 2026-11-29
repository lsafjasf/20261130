package mixroute

import (
	"reflect"
	"strings"
	"testing"
)

func TestLoadGraphAppliesBatchesInStableOrder(t *testing.T) {
	input := `{
		"nodes": [
			{"id": "vocal", "kind": "source"},
			{"id": "bus", "kind": "bus"},
			{"id": "compressor", "kind": "compressor"},
			{"id": "master", "kind": "output"}
		],
		"routes": [
			{"from": "vocal", "to": "bus"},
			{"from": "bus", "to": "compressor"}
		],
		"batches": [
			{"sends": [
				{"from": "compressor", "to": "master"},
				{"from": "bus", "to": "master"}
			]}
		]
	}`
	graph, err := LoadGraph(strings.NewReader(input))
	if err != nil {
		t.Fatalf("LoadGraph() error = %v", err)
	}
	want := []Send{
		{From: "vocal", To: "bus"},
		{From: "bus", To: "compressor"},
		{From: "compressor", To: "master"},
		{From: "bus", To: "master"},
	}
	if got := graph.Sends(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Sends() = %#v, want %#v", got, want)
	}
	if got := len(graph.Analyze().Paths); got != 2 {
		t.Fatalf("path count = %d, want 2", got)
	}
}

func TestLoadGraphRejectsUnknownFieldsAndRouteAliases(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{
			name:  "unknown field",
			input: `{"nodes": [], "inptu": []}`,
		},
		{
			name: "multiple route aliases",
			input: `{
				"nodes": [
					{"id": "a", "kind": "source"},
					{"id": "b", "kind": "output"}
				],
				"sends": [{"from": "a", "to": "b"}],
				"edges": [{"from": "a", "to": "b"}]
			}`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := LoadGraph(strings.NewReader(test.input)); err == nil {
				t.Fatal("LoadGraph() error = nil, want rejection")
			}
		})
	}
}
