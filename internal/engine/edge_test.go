package engine

import "testing"

func TestOfflineTargetIsRejectedNotIgnored(t *testing.T) {
	e, err := New(Config{
		Program: "cam1",
		Preview: "cam2",
		Sources: []Source{
			{ID: "cam1", Online: true},
			{ID: "cam2", Online: true},
			{ID: "cam3", Online: false},
		},
		DefaultDuration: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	result := e.Submit(Request{ID: "bad", Bus: BusProgram, Kind: KindMix, To: "cam3"})
	if result.Status != StatusRejected {
		t.Fatalf("status = %s, want rejected", result.Status)
	}
	frame := e.Step()
	if frame.State.Black || frame.State.Program != "cam1" {
		t.Fatalf("offline target affected program output: %+v", frame.State)
	}
	if len(frame.ButtonEvents) != 1 || frame.ButtonEvents[0].Accepted {
		t.Fatalf("rejected press not recorded correctly: %+v", frame.ButtonEvents)
	}
	if len(frame.Rejected) != 1 || frame.Rejected[0] != "bad" {
		t.Fatalf("rejected ids = %v", frame.Rejected)
	}
	report := e.Report()
	if report.Summary.Rejected != 1 || report.Requests[0].Status != StatusRejected {
		t.Fatalf("report = %+v", report.Summary)
	}
}

func TestDuplicateIDIsAnExplicitRejection(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 4)
	submit(t, e, "same", BusProgram, KindMix, 4)
	second := submit(t, e, "same", BusPreview, KindMix, 4)
	if second.Status != StatusRejected {
		t.Fatalf("duplicate status = %s, want rejected", second.Status)
	}
	frame := e.Step()
	if len(frame.ButtonEvents) != 2 {
		t.Fatalf("button events = %d, want both presses", len(frame.ButtonEvents))
	}
	report := e.Report()
	if len(report.Requests) != 2 {
		t.Fatalf("requests = %d, want 2 lifecycle records", len(report.Requests))
	}
	if report.Requests[0].ID != "same" || report.Requests[1].ID != "same" {
		t.Fatalf("request ids = %q, %q", report.Requests[0].ID, report.Requests[1].ID)
	}
	if report.Summary.Rejected != 1 {
		t.Fatalf("rejected = %d, want 1", report.Summary.Rejected)
	}
}

func TestQueueCapacityRejectsExplicitly(t *testing.T) {
	e, err := New(Config{
		Program:         "cam1",
		Preview:         "cam2",
		Sources:         testSources("cam1", "cam2"),
		DefaultDuration: 2,
		MaxQueue:        1,
	})
	if err != nil {
		t.Fatal(err)
	}
	submit(t, e, "r1", BusProgram, KindMix, 2)
	submit(t, e, "r2", BusPreview, KindMix, 2)
	third := submit(t, e, "r3", BusProgram, KindMix, 2)
	if third.Status != StatusRejected || third.Reason != "transition queue is full" {
		t.Fatalf("third = %+v", third)
	}
	stepN(t, e, 4)
	report := e.Report()
	if report.Summary.Completed != 2 || report.Summary.Rejected != 1 {
		t.Fatalf("summary = %+v", report.Summary)
	}
	if len(report.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v, want one queued and one rejected", report.Conflicts)
	}
}

func TestCutCommitsInOneStep(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 12)
	submit(t, e, "cut", BusProgram, KindCut, 99)
	frame := e.Step()
	if frame.State.Program != "cam2" || frame.State.Preview != "cam1" {
		t.Fatalf("cut state = %+v", frame.State)
	}
	if e.Report().Requests[0].DurationFrames != 1 {
		t.Fatalf("cut duration = %d", e.Report().Requests[0].DurationFrames)
	}
}

func TestCancelBusLeavesOtherQueueIntact(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 2)
	submit(t, e, "r1", BusProgram, KindMix, 2)
	submit(t, e, "r2", BusPreview, KindMix, 2)
	submit(t, e, "r3", BusProgram, KindMix, 2)
	submit(t, e, "r4", BusPreview, KindMix, 2)

	result := e.CancelBus(BusPreview, "preview operator aborted")
	if !result.Cancelled || len(result.Affected) != 2 {
		t.Fatalf("cancel bus = %+v", result)
	}
	if e.Snapshot().Program != "cam1" {
		t.Fatal("cancel bus aborted the other bus's active request")
	}
	stepN(t, e, 4)
	report := e.Report()
	if report.Requests[0].Status != StatusCompleted || report.Requests[2].Status != StatusCompleted {
		t.Fatalf("program requests did not finish: %+v", report.Requests)
	}
	if report.Requests[1].Status != StatusCancelled || report.Requests[3].Status != StatusCancelled {
		t.Fatalf("preview requests were not cancelled: %+v", report.Requests)
	}
}

func TestUnknownCancelIsRecordedNoop(t *testing.T) {
	e := newTestEngine(t, "cam1", "cam2", 2)
	result := e.Cancel("missing", "stray cancel")
	if result.Cancelled {
		t.Fatal("unknown request reported cancelled")
	}
	frame := e.Step()
	if !frame.Buttons[string(ButtonCancel)] {
		t.Fatal("cancel press not recorded")
	}
	if len(frame.ButtonEvents) != 1 || frame.ButtonEvents[0].Result != "cancel_noop" {
		t.Fatalf("button events = %+v", frame.ButtonEvents)
	}
}

func TestNewRejectsOfflineInitialBus(t *testing.T) {
	_, err := New(Config{
		Program: "cam1",
		Preview: "cam2",
		Sources: []Source{
			{ID: "cam1", Online: true},
			{ID: "cam2", Online: false},
		},
	})
	if err == nil {
		t.Fatal("New accepted an offline preview bus")
	}
}
