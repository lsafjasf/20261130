package engine

import (
	"encoding/json"
	"strings"
	"testing"
)

func testSources(ids ...SourceID) []Source {
	out := make([]Source, 0, len(ids))
	for _, id := range ids {
		out = append(out, Source{ID: id, Online: true})
	}
	return out
}

func newTestEngine(t *testing.T, program, preview SourceID, duration int) *Engine {
	t.Helper()
	e, err := New(Config{
		Program:         program,
		Preview:         preview,
		Sources:         testSources("cam1", "cam2", "cam3"),
		DefaultDuration: duration,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

func submit(t *testing.T, e *Engine, id string, bus Bus, kind Kind, duration int) SubmitResult {
	t.Helper()
	return e.Submit(Request{ID: id, Bus: bus, Kind: kind, DurationFrames: duration})
}

func stepN(t *testing.T, e *Engine, n int) []FrameRecord {
	t.Helper()
	frames := make([]FrameRecord, 0, n)
	for i := 0; i < n; i++ {
		frame := e.Step()
		if frame.State.Black {
			t.Fatalf("frame %d unexpectedly black: %s", frame.Frame, frame.State.BlackReason)
		}
		frames = append(frames, frame)
	}
	return frames
}

func TestSimultaneousTriggersQueueSecondAndNeverBlack(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)

	first := submit(t, e, "pgm-take", BusProgram, KindMix, 4)
	if first.Status != StatusActive {
		t.Fatalf("first status = %s, want active", first.Status)
	}
	second := submit(t, e, "pvw-take", BusPreview, KindMix, 4)
	if second.Status != StatusQueued {
		t.Fatalf("second status = %s, want queued", second.Status)
	}
	if second.BlockedBy != "pgm-take" || second.QueuePosition != 1 {
		t.Fatalf("second arbitration = %+v", second)
	}

	firstFour := stepN(t, e, 4)
	if firstFour[0].State.Program != "cam1" || firstFour[2].State.Program != "cam1" {
		t.Fatal("program changed before the first transition committed")
	}
	if firstFour[3].State.Program != "cam2" || firstFour[3].State.Preview != "cam1" {
		t.Fatalf("first commit state = %+v", firstFour[3].State)
	}
	if len(firstFour[3].State.Queue) != 1 {
		t.Fatalf("second request disappeared after first commit: %+v", firstFour[3].State.Queue)
	}

	secondFour := stepN(t, e, 4)
	last := secondFour[3]
	if last.State.Program != "cam1" || last.State.Preview != "cam2" {
		t.Fatalf("second commit state = %+v", last.State)
	}

	report := e.Report()
	if got := report.Summary.Completed; got != 2 {
		t.Fatalf("completed = %d, want 2", got)
	}
	if got := report.Summary.QueuedConflicts; got != 1 {
		t.Fatalf("queued conflicts = %d, want 1", got)
	}
	if got := report.Summary.BlackFrames; got != 0 {
		t.Fatalf("black frames = %d, want 0", got)
	}
	if len(report.Requests) != 2 {
		t.Fatalf("requests = %d, want 2", len(report.Requests))
	}
	queued := report.Requests[1]
	if queued.Status != StatusCompleted {
		t.Fatalf("second request status = %s, want completed", queued.Status)
	}
	if queued.StartedFrame == nil || *queued.StartedFrame != 4 {
		t.Fatalf("second started frame = %v, want 4", queued.StartedFrame)
	}
	if queued.FinishedFrame == nil || *queued.FinishedFrame != 7 {
		t.Fatalf("second finished frame = %v, want 7", queued.FinishedFrame)
	}
}

func TestFrameZeroRecordsBothButtonsAndConflict(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)
	submit(t, e, "pgm-take", BusProgram, KindMix, 4)
	submit(t, e, "pvw-take", BusPreview, KindMix, 4)

	frame := e.Step()
	if !frame.Buttons[string(ButtonProgramTransition)] {
		t.Fatal("program transition button was not recorded as pressed")
	}
	if !frame.Buttons[string(ButtonPreviewTransition)] {
		t.Fatal("preview transition button was not recorded as pressed")
	}
	if len(frame.ButtonEvents) != 2 {
		t.Fatalf("button events = %d, want 2", len(frame.ButtonEvents))
	}
	if len(frame.Conflicts) != 1 || frame.Conflicts[0].RequestID != "pvw-take" {
		t.Fatalf("conflicts = %+v", frame.Conflicts)
	}
	if frame.Conflicts[0].Resolution != "queued" {
		t.Fatalf("conflict resolution = %s, want queued", frame.Conflicts[0].Resolution)
	}
	if len(frame.Started) != 1 || frame.Started[0] != "pgm-take" {
		t.Fatalf("started = %v", frame.Started)
	}
}

func TestFIFOQueueStartsEveryRequest(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 2)
	submit(t, e, "r1", BusProgram, KindMix, 2)
	submit(t, e, "r2", BusPreview, KindMix, 2)
	submit(t, e, "r3", BusProgram, KindMix, 2)
	submit(t, e, "r4", BusPreview, KindMix, 2)
	stepN(t, e, 8)

	report := e.Report()
	wantStart := []int{0, 2, 4, 6}
	for i, req := range report.Requests {
		if req.Status != StatusCompleted {
			t.Fatalf("%s status = %s", req.ID, req.Status)
		}
		if req.StartedFrame == nil || *req.StartedFrame != wantStart[i] {
			t.Fatalf("%s started = %v, want %d", req.ID, req.StartedFrame, wantStart[i])
		}
	}
	if report.Summary.BlackFrames != 0 {
		t.Fatalf("black frames = %d", report.Summary.BlackFrames)
	}
}

func TestCancelQueuedNeverRuns(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)
	submit(t, e, "r1", BusProgram, KindMix, 4)
	submit(t, e, "r2", BusPreview, KindMix, 4)

	result := e.Cancel("r2", "operator released preview trigger")
	if !result.Cancelled || result.CancelledFrom != StatusQueued {
		t.Fatalf("cancel result = %+v", result)
	}
	frames := stepN(t, e, 4)
	if !frames[0].Buttons[string(ButtonCancel)] {
		t.Fatal("cancel button was not recorded")
	}

	report := e.Report()
	if report.Requests[1].Status != StatusCancelled {
		t.Fatalf("r2 status = %s, want cancelled", report.Requests[1].Status)
	}
	if report.Requests[1].StartedFrame != nil {
		t.Fatalf("cancelled queued request started at %v", report.Requests[1].StartedFrame)
	}
	if report.Summary.Completed != 1 || report.Summary.Cancelled != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
}

func TestCancelActiveRollsBackAndDrainsQueue(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 8)
	submit(t, e, "r1", BusProgram, KindMix, 8)
	submit(t, e, "r2", BusPreview, KindMix, 4)
	stepN(t, e, 3)

	result := e.Cancel("r1", "abort take")
	if !result.Cancelled || result.CancelledFrom != StatusActive {
		t.Fatalf("cancel result = %+v", result)
	}
	snap := e.Snapshot()
	if snap.Program != "cam1" || snap.Preview != "cam2" {
		t.Fatalf("active cancel did not roll back buses: %+v", snap)
	}
	if snap.EngineState != "idle" {
		t.Fatalf("engine state = %s, want idle after cancel", snap.EngineState)
	}

	frames := stepN(t, e, 4)
	if frames[0].Started[0] != "r2" {
		t.Fatalf("queued request did not start after cancel: %+v", frames[0].Started)
	}
	if frames[3].State.Program != "cam2" {
		t.Fatalf("queued request did not commit: %+v", frames[3].State)
	}
	report := e.Report()
	if report.Requests[0].Status != StatusCancelled {
		t.Fatalf("r1 status = %s", report.Requests[0].Status)
	}
	if report.Summary.Completed != 1 || report.Summary.Cancelled != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
}

func TestCancelAtLastMomentPreventsCommit(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 2)
	submit(t, e, "r1", BusProgram, KindMix, 2)
	stepN(t, e, 1)
	e.Cancel("r1", "abort before commit")
	frame := e.Step()
	if frame.State.Program != "cam1" || frame.State.Preview != "cam2" {
		t.Fatalf("cancel committed a transition: %+v", frame.State)
	}
	if e.Report().Summary.Completed != 0 {
		t.Fatal("cancelled request counted as completed")
	}
}

func TestEmptyFrameTraceHasNoNullArrays(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)
	frame := e.Step()
	if len(frame.Buttons) != len(AllButtons) {
		t.Fatalf("buttons = %+v", frame.Buttons)
	}
	for _, button := range AllButtons {
		if frame.Buttons[string(button)] {
			t.Fatalf("button %s pressed on idle frame", button)
		}
	}
	data, err := json.Marshal(frame)
	if err != nil {
		t.Fatal(err)
	}
	for _, needle := range []string{`"button_events":[]`, `"started":[]`, `"conflicts":[]`, `"queue":[]`} {
		if !strings.Contains(string(data), needle) {
			t.Fatalf("frame JSON missing %s: %s", needle, data)
		}
	}
}
