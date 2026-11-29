package mixroute

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestBatchPreservesSendAndProcessingOrder(t *testing.T) {
	graph := NewGraph()
	err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "vocal", Kind: KindSource},
			{ID: "bus", Kind: KindBus},
			{ID: "compressor", Kind: KindCompressor},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{
			{From: "vocal", To: "bus"},
			{From: "bus", To: "compressor"},
			{From: "compressor", To: "master"},
			{From: "bus", To: "master"},
		},
	})
	if err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	err = graph.AddBatch(Batch{
		Nodes: []Node{{ID: "limiter", Kind: KindEffect}},
		Sends: []Send{
			{From: "compressor", To: "limiter"},
			{From: "limiter", To: "master"},
		},
	})
	if err != nil {
		t.Fatalf("second AddBatch() error = %v", err)
	}

	want := []Send{
		{From: "vocal", To: "bus"},
		{From: "bus", To: "compressor"},
		{From: "compressor", To: "master"},
		{From: "bus", To: "master"},
		{From: "compressor", To: "limiter"},
		{From: "limiter", To: "master"},
	}
	if got := graph.Sends(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Sends() = %#v, want %#v", got, want)
	}

	analysis := graph.Analyze()
	wantProcessing := []string{"bus", "compressor", "limiter"}
	if !reflect.DeepEqual(analysis.ProcessingOrder, wantProcessing) {
		t.Fatalf("ProcessingOrder = %#v, want %#v", analysis.ProcessingOrder, wantProcessing)
	}
}

func TestAddBatchIsAtomic(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "source", Kind: KindSource},
			{ID: "output", Kind: KindOutput},
		},
		Sends: []Send{{From: "source", To: "output"}},
	}); err != nil {
		t.Fatalf("setup AddBatch() error = %v", err)
	}
	beforeNodes := graph.Nodes()
	beforeSends := graph.Sends()

	err := graph.AddBatch(Batch{
		Nodes: []Node{{ID: "effect", Kind: KindEffect}},
		Sends: []Send{{From: "effect", To: "missing"}},
	})
	if err == nil {
		t.Fatal("AddBatch() error = nil, want unknown destination error")
	}
	if got := graph.Nodes(); !reflect.DeepEqual(got, beforeNodes) {
		t.Fatalf("Nodes() changed after failed batch: %#v", got)
	}
	if got := graph.Sends(); !reflect.DeepEqual(got, beforeSends) {
		t.Fatalf("Sends() changed after failed batch: %#v", got)
	}
}

func TestReplaceSendsUsesSuppliedOrder(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "a", Kind: KindSource},
			{ID: "b", Kind: KindSource},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{
			{From: "a", To: "master"},
			{From: "b", To: "master"},
		},
	}); err != nil {
		t.Fatalf("setup AddBatch() error = %v", err)
	}

	want := []Send{
		{From: "b", To: "master"},
		{From: "a", To: "master"},
	}
	if err := graph.ReplaceSends(want); err != nil {
		t.Fatalf("ReplaceSends() error = %v", err)
	}
	if got := graph.Sends(); !reflect.DeepEqual(got, want) {
		t.Fatalf("Sends() = %#v, want %#v", got, want)
	}
}

func TestParallelCompressorKeepsBothPaths(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "vocal", Kind: KindSource},
			{ID: "bus", Kind: KindBus},
			{ID: "compressor", Kind: KindCompressor},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{
			{From: "vocal", To: "bus"},
			{From: "bus", To: "compressor"},
			{From: "compressor", To: "master"},
			{From: "bus", To: "master"},
		},
	}); err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	plan := NewPlan(graph)
	wantPaths := []SignalPath{
		{Source: "vocal", Output: "master", Nodes: []string{"vocal", "bus", "compressor", "master"}},
		{Source: "vocal", Output: "master", Nodes: []string{"vocal", "bus", "master"}},
	}
	if !reflect.DeepEqual(plan.Analysis.Paths, wantPaths) {
		t.Fatalf("Paths = %#v, want %#v", plan.Analysis.Paths, wantPaths)
	}
	wantEffects := []string{"bus", "compressor"}
	if !reflect.DeepEqual(plan.Analysis.ProcessingOrder, wantEffects) {
		t.Fatalf("ProcessingOrder = %#v, want %#v", plan.Analysis.ProcessingOrder, wantEffects)
	}

	var output strings.Builder
	previewAtCallback := ""
	callbackCount := 0
	err := plan.ExecuteWithPreview(&output, func(step Step) error {
		callbackCount++
		if previewAtCallback == "" {
			previewAtCallback = output.String()
		}
		return nil
	})
	if err != nil {
		t.Fatalf("ExecuteWithPreview() error = %v", err)
	}
	if callbackCount != 4 {
		t.Fatalf("callback count = %d, want 4", callbackCount)
	}
	for _, path := range wantPaths {
		if !strings.Contains(previewAtCallback, path.String()) {
			t.Errorf("preview did not contain complete path %q:\n%s", path, previewAtCallback)
		}
	}
}

func TestRenderShowsEverySource(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "vocal", Kind: KindSource},
			{ID: "guitar", Kind: KindSource},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{{From: "vocal", To: "master"}},
	}); err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	var output strings.Builder
	if err := NewPlan(graph).Render(&output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}
	rendered := output.String()
	for _, want := range []string{
		"[vocal]",
		"vocal -> master",
		"[guitar]",
		`source "guitar" has no complete path to an output`,
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("Render() missing %q:\n%s", want, rendered)
		}
	}
}

func TestFeedbackLoopBlocksExecutionBeforeCallback(t *testing.T) {
	graph := NewGraph()
	if err := graph.AddBatch(Batch{
		Nodes: []Node{
			{ID: "vocal", Kind: KindSource},
			{ID: "bus", Kind: KindBus},
			{ID: "compressor", Kind: KindCompressor},
			{ID: "limiter", Kind: KindEffect},
			{ID: "master", Kind: KindOutput},
		},
		Sends: []Send{
			{From: "vocal", To: "bus"},
			{From: "bus", To: "compressor"},
			{From: "compressor", To: "limiter"},
			{From: "limiter", To: "compressor"},
			{From: "bus", To: "master"},
		},
	}); err != nil {
		t.Fatalf("AddBatch() error = %v", err)
	}

	plan := NewPlan(graph)
	wantLoops := [][]string{{"compressor", "limiter", "compressor"}}
	if !reflect.DeepEqual(plan.Analysis.FeedbackLoops, wantLoops) {
		t.Fatalf("FeedbackLoops = %#v, want %#v", plan.Analysis.FeedbackLoops, wantLoops)
	}
	if err := plan.Validate(); !errors.Is(err, ErrFeedbackLoop) {
		t.Fatalf("Validate() error = %v, want ErrFeedbackLoop", err)
	}

	var output strings.Builder
	callbackCount := 0
	err := plan.ExecuteWithPreview(&output, func(Step) error {
		callbackCount++
		return nil
	})
	if !errors.Is(err, ErrFeedbackLoop) {
		t.Fatalf("ExecuteWithPreview() error = %v, want ErrFeedbackLoop", err)
	}
	if callbackCount != 0 {
		t.Fatalf("callback count = %d, want 0", callbackCount)
	}
	if !strings.Contains(output.String(), "compressor -> limiter -> compressor") {
		t.Fatalf("preview did not contain feedback loop:\n%s", output.String())
	}
}
