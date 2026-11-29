package engine

import (
	"fmt"
	"sync"
	"testing"
)

func TestConcurrentSubmitsHaveOneOwnerAndAllComplete(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 1)

	const requests = 20
	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]SubmitResult, requests)
	for i := 0; i < requests; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			bus := BusProgram
			if i%2 == 1 {
				bus = BusPreview
			}
			results[i] = e.Submit(Request{
				ID:             fmt.Sprintf("r%02d", i),
				Bus:            bus,
				Kind:           KindMix,
				DurationFrames: 1,
			})
		}(i)
	}
	close(start)
	wg.Wait()

	active := 0
	for _, result := range results {
		switch result.Status {
		case StatusActive:
			active++
		case StatusQueued:
		default:
			t.Fatalf("request %s status = %s (%s)", result.RequestID, result.Status, result.Reason)
		}
	}
	if active != 1 {
		t.Fatalf("active owners = %d, want exactly 1", active)
	}
	snap := e.Snapshot()
	if snap.EngineState != "active" || snap.Active == nil {
		t.Fatalf("snapshot = %+v", snap)
	}
	if len(snap.Queue) != requests-1 {
		t.Fatalf("queue = %d, want %d", len(snap.Queue), requests-1)
	}

	stepN(t, e, requests)
	report := e.Report()
	if report.Summary.Completed != requests {
		t.Fatalf("completed = %d, want %d", report.Summary.Completed, requests)
	}
	if report.Summary.Rejected != 0 {
		t.Fatalf("rejected = %d", report.Summary.Rejected)
	}
	if report.Summary.QueuedConflicts != requests-1 {
		t.Fatalf("conflicts = %d, want %d", report.Summary.QueuedConflicts, requests-1)
	}
	if report.Summary.BlackFrames != 0 {
		t.Fatalf("black frames = %d", report.Summary.BlackFrames)
	}
	startFrames := make(map[int]string)
	for _, req := range report.Requests {
		if req.StartedFrame == nil {
			t.Fatalf("%s never started", req.ID)
		}
		if other, exists := startFrames[*req.StartedFrame]; exists {
			t.Fatalf("%s and %s started on the same frame %d", other, req.ID, *req.StartedFrame)
		}
		startFrames[*req.StartedFrame] = req.ID
	}
}

func TestConcurrentCancelAndSubmitAreAccountedFor(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)
	submit(t, e, "owner", BusProgram, KindMix, 4)

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i == 0 {
				e.Cancel("owner", "concurrent abort")
				return
			}
			e.Submit(Request{
				ID:             fmt.Sprintf("q%d", i),
				Bus:            BusPreview,
				Kind:           KindCut,
				DurationFrames: 1,
			})
		}(i)
	}
	wg.Wait()
	stepN(t, e, 12)

	report := e.Report()
	if report.Summary.BlackFrames != 0 {
		t.Fatalf("black frames = %d", report.Summary.BlackFrames)
	}
	if report.Summary.Completed+report.Summary.Cancelled+report.Summary.Rejected != len(report.Requests) {
		t.Fatalf("unaccounted requests: summary=%+v requests=%d", report.Summary, len(report.Requests))
	}
}
