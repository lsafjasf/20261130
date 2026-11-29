package clock

import "testing"

func applyAll(c *UnifiedClock, events ...Event) []Record {
	recs := make([]Record, 0, len(events))
	for _, ev := range events {
		recs = append(recs, c.Apply(ev))
	}
	return recs
}

func TestMonotonicNeverRegresses(t *testing.T) {
	c := New()
	recs := applyAll(c,
		Event{Source: SourceTiming, Seq: 1, MatchTimeMS: 62_000},
		Event{Source: SourceGraphics, Seq: 1, MatchTimeMS: 58_000}, // director switch to lagging feed
		Event{Source: SourceVideo, Seq: 1, MatchTimeMS: 60_000},
	)
	if recs[1].Kind != "reject" || recs[1].Reason != RejectStale {
		t.Fatalf("stale graphics event not rejected: %+v", recs[1])
	}
	if recs[2].Kind != "reject" || recs[2].Reason != RejectStale {
		t.Fatalf("stale video event not rejected: %+v", recs[2])
	}
	if got := c.Snapshot().MatchTimeMS; got != 62_000 {
		t.Fatalf("clock regressed: got %dms want 62000ms", got)
	}
}

func TestDuplicateSeqRejected(t *testing.T) {
	c := New()
	recs := applyAll(c,
		Event{Source: SourceTiming, Seq: 5, MatchTimeMS: 10_000},
		Event{Source: SourceTiming, Seq: 5, MatchTimeMS: 99_000}, // replayed seq
		Event{Source: SourceTiming, Seq: 4, MatchTimeMS: 99_000}, // out-of-order seq
	)
	if recs[1].Reason != RejectDuplicate || recs[2].Reason != RejectDuplicate {
		t.Fatalf("duplicates not rejected: %+v %+v", recs[1], recs[2])
	}
	if got := c.Snapshot().MatchTimeMS; got != 10_000 {
		t.Fatalf("duplicate overwrote state: got %dms", got)
	}
}

func TestStaleSeqConsumedButValueHeld(t *testing.T) {
	c := New()
	applyAll(c,
		Event{Source: SourceTiming, Seq: 1, MatchTimeMS: 62_000},
		Event{Source: SourceGraphics, Seq: 1, MatchTimeMS: 58_000}, // stale, consumed
	)
	recs := applyAll(c,
		Event{Source: SourceGraphics, Seq: 2, MatchTimeMS: 63_000}, // stream recovers
	)
	if recs[0].Kind != "transition" || recs[0].NewMS != 63_000 {
		t.Fatalf("recovered stream did not advance clock: %+v", recs[0])
	}
}

func TestTransitionVersionIncrements(t *testing.T) {
	c := New()
	recs := applyAll(c,
		Event{Source: SourceTiming, Seq: 1, MatchTimeMS: 1_000},
		Event{Source: SourceVideo, Seq: 1, MatchTimeMS: 2_000},
		Event{Source: SourceGraphics, Seq: 1, MatchTimeMS: 3_000},
	)
	for i, rec := range recs {
		if rec.Kind != "transition" || rec.Version != uint64(i+1) {
			t.Fatalf("bad transition %d: %+v", i, rec)
		}
	}
	if recs[2].OldMS != 2_000 || recs[2].NewMS != 3_000 {
		t.Fatalf("transition did not record old->new: %+v", recs[2])
	}
}

func TestSameValueIsNoop(t *testing.T) {
	c := New()
	recs := applyAll(c,
		Event{Source: SourceTiming, Seq: 1, MatchTimeMS: 5_000},
		Event{Source: SourceGraphics, Seq: 1, MatchTimeMS: 5_000},
	)
	if recs[1].Kind != "reject" || recs[1].Reason != RejectNoop {
		t.Fatalf("equal value should be noop: %+v", recs[1])
	}
	if got := c.Snapshot().Version; got != 1 {
		t.Fatalf("noop bumped version: got %d", got)
	}
}

func TestConcurrentApplyKeepsMonotonic(t *testing.T) {
	c := New()
	done := make(chan struct{})
	go func() {
		for i := uint64(1); i <= 1000; i++ {
			c.Apply(Event{Source: SourceTiming, Seq: i, MatchTimeMS: int64(i)})
		}
		close(done)
	}()
	for i := uint64(1); i <= 1000; i++ {
		c.Apply(Event{Source: SourceVideo, Seq: i, MatchTimeMS: int64(i)})
	}
	<-done
	st := c.Snapshot()
	if st.MatchTimeMS != 1000 {
		t.Fatalf("final clock = %dms, want 1000ms", st.MatchTimeMS)
	}
}
