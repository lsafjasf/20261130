package replaygate

import (
	"errors"
	"fmt"
	"sync"
	"testing"
)

func mustTrigger(t *testing.T, g *Gate, eventID string, r Range) TriggerResult {
	t.Helper()
	result, err := g.Trigger(TriggerRequest{EventID: eventID, Range: r})
	if err != nil {
		t.Fatalf("Trigger(%s, %v): %v", eventID, r, err)
	}
	return result
}

func mustClip(t *testing.T, g *Gate, eventID, clipID string, r Range) AcceptResult {
	t.Helper()
	result, err := g.AcceptClip(ClipResponse{
		EventID: eventID,
		ClipID:  clipID,
		Range:   r,
	})
	if err != nil {
		t.Fatalf("AcceptClip(%s, %s, %v): %v", eventID, clipID, r, err)
	}
	return result
}

func TestTripleTriggerCollapsesToSingleDispatch(t *testing.T) {
	g := New()
	eventID := "goal-42"
	ranges := []Range{{100, 120}, {101, 120}, {100, 119}}

	var groupID string
	for i, r := range ranges {
		result := mustTrigger(t, g, eventID, r)
		if i == 0 {
			if !result.Dispatch || result.Duplicate {
				t.Fatalf("first trigger should dispatch: %+v", result)
			}
			groupID = result.GroupID
		} else {
			if result.Dispatch || !result.Duplicate {
				t.Fatalf("trigger %d should be idempotent: %+v", i, result)
			}
			if result.GroupID != groupID {
				t.Fatalf("trigger %d group = %q, want %q", i, result.GroupID, groupID)
			}
		}
	}

	event, ok := g.Event(eventID)
	if !ok {
		t.Fatal("event missing")
	}
	if len(event.Groups) != 1 {
		t.Fatalf("groups = %d, want 1", len(event.Groups))
	}
	if event.TriggerCount != 3 || event.DuplicateTriggerCount != 2 {
		t.Fatalf("trigger counters = %d/%d, want 3/2", event.TriggerCount, event.DuplicateTriggerCount)
	}
	if event.Groups[0].Range != ranges[0] {
		t.Fatalf("canonical range = %v, want first range %v", event.Groups[0].Range, ranges[0])
	}
}

func TestRangeOutsideToleranceCreatesNewGroup(t *testing.T) {
	g, err := NewWithConfig(Config{Tolerance: 1})
	if err != nil {
		t.Fatal(err)
	}
	first := mustTrigger(t, g, "goal", Range{100, 120})
	second := mustTrigger(t, g, "goal", Range{103, 120})

	if !second.Dispatch || second.Duplicate {
		t.Fatalf("outside-tolerance trigger should dispatch: %+v", second)
	}
	if second.GroupID == first.GroupID {
		t.Fatal("outside-tolerance trigger reused a group")
	}
	event, _ := g.Event("goal")
	if len(event.Groups) != 2 {
		t.Fatalf("groups = %d, want 2", len(event.Groups))
	}
}

func TestOnlyBestClipIsPrepared(t *testing.T) {
	g := New()
	trigger := mustTrigger(t, g, "goal", Range{100, 120})
	eventID := "goal"

	mustClip(t, g, eventID, "near-a", Range{101, 120})
	exact := mustClip(t, g, eventID, "exact-b", Range{100, 120})
	lateRank := mustClip(t, g, eventID, "near-c", Range{100, 121})

	if !exact.Changed {
		t.Fatal("exact response should replace the earlier near match")
	}
	if lateRank.Changed {
		t.Fatal("worse response must not replace the prepared clip")
	}

	prepared, ok := g.Prepared(eventID)
	if !ok {
		t.Fatal("no prepared clip")
	}
	if prepared.ClipID != "exact-b" || prepared.Range != (Range{100, 120}) {
		t.Fatalf("prepared = %+v, want exact-b 100-120", prepared)
	}
	event, _ := g.Event(eventID)
	if len(event.Clips) != 3 {
		t.Fatalf("recorded clips = %d, want 3", len(event.Clips))
	}
	if len(event.Groups) != 1 || event.Groups[0].GroupID != trigger.GroupID {
		t.Fatalf("unexpected groups: %+v", event.Groups)
	}
}

func TestOperatorLockRejectsLateResponses(t *testing.T) {
	g := New()
	mustTrigger(t, g, "goal", Range{100, 120})
	mustClip(t, g, "goal", "manual-a", Range{100, 120})
	mustClip(t, g, "goal", "auto-b", Range{100, 120})

	selection, err := g.Select("goal", "manual-a", "operator-7")
	if err != nil {
		t.Fatalf("Select: %v", err)
	}
	if selection.ClipID != "manual-a" || selection.OperatorID != "operator-7" {
		t.Fatalf("selection = %+v", selection)
	}

	late := mustClip(t, g, "goal", "late-c", Range{100, 120})
	if !late.Locked || !late.Recorded {
		t.Fatalf("late response should be recorded under lock: %+v", late)
	}
	if late.PreparedClipID != "manual-a" || late.Changed {
		t.Fatalf("late response changed selection: %+v", late)
	}

	prepared, _ := g.Prepared("goal")
	if prepared.ClipID != "manual-a" || !prepared.Manual || prepared.LockedBy != "operator-7" {
		t.Fatalf("prepared = %+v, want manual-a locked by operator-7", prepared)
	}
	event, _ := g.Event("goal")
	if len(event.LateResponses) != 1 || event.LateResponses[0].ClipID != "late-c" {
		t.Fatalf("late responses = %+v", event.LateResponses)
	}
	for _, clip := range event.Clips {
		if clip.ClipID == "late-c" && !clip.Late {
			t.Fatal("late clip not marked late")
		}
	}
}

func TestLockOwnershipAndUnlock(t *testing.T) {
	g := New()
	mustTrigger(t, g, "goal", Range{100, 120})
	mustClip(t, g, "goal", "a", Range{100, 120})
	mustClip(t, g, "goal", "b", Range{101, 120})

	if _, err := g.Select("goal", "a", "op-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Select("goal", "b", "op-b"); !errors.Is(err, ErrLockedByOther) {
		t.Fatalf("other operator select err = %v, want ErrLockedByOther", err)
	}
	if err := g.Unlock("goal", "op-b"); !errors.Is(err, ErrNotLockOwner) {
		t.Fatalf("other operator unlock err = %v, want ErrNotLockOwner", err)
	}
	if _, err := g.Select("goal", "b", "op-a"); err != nil {
		t.Fatalf("lock owner should be able to reselect: %v", err)
	}
	if err := g.Unlock("goal", "op-a"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if err := g.Unlock("goal", "op-a"); err != nil {
		t.Fatalf("second Unlock should be idempotent: %v", err)
	}
	prepared, _ := g.Prepared("goal")
	if prepared.Manual || prepared.LockedBy != "" {
		t.Fatalf("prepared still locked after unlock: %+v", prepared)
	}
	if prepared.ClipID != "a" {
		t.Fatalf("auto choice after unlock = %q, want earliest best candidate a", prepared.ClipID)
	}
}

func TestServerResponseIsIdempotent(t *testing.T) {
	g := New()
	mustTrigger(t, g, "goal", Range{100, 120})
	first, err := g.AcceptClip(ClipResponse{
		EventID:    "goal",
		ResponseID: "response-1",
		ClipID:     "clip-a",
		Range:      Range{100, 120},
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := g.AcceptClip(ClipResponse{
		EventID:    "goal",
		ResponseID: "response-1",
		ClipID:     "clip-a",
		Range:      Range{100, 120},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !first.Recorded || second.Recorded || !second.Duplicate {
		t.Fatalf("first=%+v second=%+v", first, second)
	}
	event, _ := g.Event("goal")
	if len(event.Clips) != 1 {
		t.Fatalf("clips = %d, want 1", len(event.Clips))
	}
}

func TestRejectsBadInputsAndMismatchedResponses(t *testing.T) {
	g := New()
	if _, err := g.Trigger(TriggerRequest{Range: Range{1, 2}}); !errors.Is(err, ErrInvalidEventID) {
		t.Fatalf("empty event err = %v", err)
	}
	if _, err := g.Trigger(TriggerRequest{EventID: "goal", Range: Range{3, 2}}); !errors.Is(err, ErrInvalidRange) {
		t.Fatalf("bad range err = %v", err)
	}
	if _, err := g.AcceptClip(ClipResponse{EventID: "missing", ClipID: "a", Range: Range{1, 2}}); !errors.Is(err, ErrUnknownEvent) {
		t.Fatalf("unknown event err = %v", err)
	}
	mustTrigger(t, g, "goal", Range{100, 120})
	if _, err := g.AcceptClip(ClipResponse{EventID: "goal", ClipID: "a", Range: Range{200, 220}}); !errors.Is(err, ErrRangeMismatch) {
		t.Fatalf("mismatched range err = %v", err)
	}
	if _, err := g.AcceptClip(ClipResponse{
		EventID:   "goal",
		TriggerID: "not-a-group",
		ClipID:    "a",
		Range:     Range{100, 120},
	}); !errors.Is(err, ErrUnknownTrigger) {
		t.Fatalf("unknown trigger err = %v", err)
	}
	if _, err := g.Select("goal", "missing", "op"); !errors.Is(err, ErrUnknownClip) {
		t.Fatalf("unknown clip err = %v", err)
	}
}

func TestResponseUsesNearestTriggerGroup(t *testing.T) {
	g, err := NewWithConfig(Config{Tolerance: 1})
	if err != nil {
		t.Fatal(err)
	}
	first := mustTrigger(t, g, "goal", Range{100, 120})
	second := mustTrigger(t, g, "goal", Range{200, 220})

	nearSecond := mustClip(t, g, "goal", "b", Range{201, 220})
	if nearSecond.GroupID != second.GroupID {
		t.Fatalf("response group = %q, want %q", nearSecond.GroupID, second.GroupID)
	}
	invalid := mustClip(t, g, "goal", "a", Range{101, 120})
	if invalid.GroupID != first.GroupID {
		t.Fatalf("response group = %q, want %q", invalid.GroupID, first.GroupID)
	}
}

func TestExplicitTriggerIDMustMatchRange(t *testing.T) {
	g := New()
	first := mustTrigger(t, g, "goal", Range{100, 120})

	if _, err := g.AcceptClip(ClipResponse{
		EventID:   "goal",
		TriggerID: first.GroupID,
		ClipID:    "a",
		Range:     Range{100, 130},
	}); !errors.Is(err, ErrRangeMismatch) {
		t.Fatalf("range mismatch err = %v", err)
	}
	result, err := g.AcceptClip(ClipResponse{
		EventID:   "goal",
		TriggerID: first.GroupID,
		ClipID:    "a",
		Range:     Range{101, 120},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.GroupID != first.GroupID {
		t.Fatalf("group = %q, want %q", result.GroupID, first.GroupID)
	}
}

func TestOnePreparedClipAcrossDistinctGroups(t *testing.T) {
	g, err := NewWithConfig(Config{Tolerance: 0})
	if err != nil {
		t.Fatal(err)
	}
	mustTrigger(t, g, "goal", Range{100, 120})
	mustTrigger(t, g, "goal", Range{200, 220})
	mustClip(t, g, "goal", "a", Range{100, 120})
	mustClip(t, g, "goal", "b", Range{200, 220})

	snapshot := g.Snapshot()
	if len(snapshot.Prepared) != 1 {
		t.Fatalf("prepared clips = %d, want 1", len(snapshot.Prepared))
	}
	if snapshot.Prepared[0].ClipID != "a" {
		t.Fatalf("prepared = %+v, want earliest exact clip a", snapshot.Prepared[0])
	}

	if _, err := g.Select("goal", "a", "director"); err != nil {
		t.Fatal(err)
	}
	mustTrigger(t, g, "goal", Range{300, 320})
	prepared, _ := g.Prepared("goal")
	if prepared.ClipID != "a" || !prepared.Manual {
		t.Fatalf("late trigger changed manual selection: %+v", prepared)
	}
}

func TestConcurrentDuplicateTriggersDispatchOnce(t *testing.T) {
	g := New()
	const workers = 64

	results := make(chan TriggerResult, workers)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			result, err := g.Trigger(TriggerRequest{
				EventID: "goal",
				Range:   Range{100 + int64(i%3), 120 - int64(i%2)},
			})
			if err != nil {
				t.Errorf("Trigger: %v", err)
				return
			}
			results <- result
		}(i)
	}
	wg.Wait()
	close(results)

	dispatches := 0
	groups := make(map[string]bool)
	for result := range results {
		if result.Dispatch {
			dispatches++
		}
		groups[result.GroupID] = true
	}
	if dispatches != 1 {
		t.Fatalf("dispatches = %d, want 1", dispatches)
	}
	if len(groups) != 1 {
		t.Fatalf("groups = %v, want one", groups)
	}
	event, _ := g.Event("goal")
	if len(event.Groups) != 1 || event.TriggerCount != workers {
		t.Fatalf("event groups=%d triggers=%d", len(event.Groups), event.TriggerCount)
	}
}

func TestConcurrentLateResponsesNeverReplaceSelection(t *testing.T) {
	g := New()
	mustTrigger(t, g, "goal", Range{100, 120})
	mustClip(t, g, "goal", "manual", Range{100, 120})
	if _, err := g.Select("goal", "manual", "op-1"); err != nil {
		t.Fatal(err)
	}

	const workers = 100
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			clipID := fmt.Sprintf("late-%03d", i)
			result, err := g.AcceptClip(ClipResponse{
				EventID: "goal",
				ClipID:  clipID,
				Range:   Range{100 + int64(i%2), 120},
			})
			if err != nil {
				t.Errorf("AcceptClip: %v", err)
				return
			}
			if !result.Locked || result.PreparedClipID != "manual" || result.Changed {
				t.Errorf("late response %s affected selection: %+v", clipID, result)
			}
		}(i)
	}
	wg.Wait()

	prepared, _ := g.Prepared("goal")
	if prepared.ClipID != "manual" || prepared.LockedBy != "op-1" {
		t.Fatalf("prepared = %+v", prepared)
	}
	event, _ := g.Event("goal")
	if len(event.LateResponses) != workers {
		t.Fatalf("late responses = %d, want %d", len(event.LateResponses), workers)
	}
}

func TestConcurrentSelectAlwaysWinsOverInFlightResponses(t *testing.T) {
	g := New()
	mustTrigger(t, g, "goal", Range{100, 120})
	mustClip(t, g, "goal", "manual", Range{100, 120})

	const workers = 100
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(workers + 1)

	go func() {
		defer wg.Done()
		<-start
		if _, err := g.Select("goal", "manual", "director"); err != nil {
			t.Errorf("Select: %v", err)
		}
	}()
	for i := 0; i < workers; i++ {
		go func(i int) {
			defer wg.Done()
			<-start
			if _, err := g.AcceptClip(ClipResponse{
				EventID: "goal",
				ClipID:  fmt.Sprintf("in-flight-%03d", i),
				Range:   Range{100, 120},
			}); err != nil {
				t.Errorf("AcceptClip: %v", err)
			}
		}(i)
	}
	close(start)
	wg.Wait()

	prepared, _ := g.Prepared("goal")
	if prepared.ClipID != "manual" || !prepared.Manual || prepared.LockedBy != "director" {
		t.Fatalf("manual selection lost the race: %+v", prepared)
	}
}
