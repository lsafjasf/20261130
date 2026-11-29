package clock

import "sync"

// UnifiedClock merges the three source timelines into one monotonic clock.
//
// Ordering rules:
//   - Per source, Seq is a high-water mark: an event whose Seq was already
//     consumed is a duplicate/late arrival and never overwrites state.
//   - The unified MatchTimeMS never regresses: an event reporting an older
//     match time is consumed (its Seq is marked seen) but rejected as stale,
//     so a director switching to a lagging feed cannot roll the clock back.
type UnifiedClock struct {
	mu    sync.Mutex
	state State
}

func New() *UnifiedClock {
	return &UnifiedClock{state: State{
		LastSeq: make(map[Source]uint64),
		Seen:    make(map[Source]bool),
	}}
}

// Apply ingests one event and returns the record describing the outcome.
// Exactly one record is produced per event; a transition record means the
// unified state jumped.
func (c *UnifiedClock) Apply(ev Event) Record {
	c.mu.Lock()
	defer c.mu.Unlock()

	s := &c.state
	base := Record{Source: ev.Source, Seq: ev.Seq, NewMS: ev.MatchTimeMS}

	// Duplicate or out-of-order on the source stream: seq not newer.
	if s.Seen[ev.Source] && ev.Seq <= s.LastSeq[ev.Source] {
		base.Kind = "reject"
		base.Reason = RejectDuplicate
		return base
	}

	// Consume the seq even if the value is stale, so the stream keeps moving.
	s.LastSeq[ev.Source] = ev.Seq
	s.Seen[ev.Source] = true

	switch {
	case ev.MatchTimeMS < s.MatchTimeMS:
		// Late data from a lagging feed must not overwrite newer state.
		base.Kind = "reject"
		base.Reason = RejectStale
		base.OldMS = s.MatchTimeMS
		return base
	case ev.MatchTimeMS == s.MatchTimeMS && s.Version > 0:
		base.Kind = "reject"
		base.Reason = RejectNoop
		base.OldMS = s.MatchTimeMS
		return base
	}

	old := s.MatchTimeMS
	s.MatchTimeMS = ev.MatchTimeMS
	s.Version++

	base.Kind = "transition"
	base.Version = s.Version
	base.OldMS = old
	return base
}

// Snapshot returns a copy of the current unified state.
func (c *UnifiedClock) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := c.state
	out.LastSeq = make(map[Source]uint64, len(c.state.LastSeq))
	for k, v := range c.state.LastSeq {
		out.LastSeq[k] = v
	}
	out.Seen = make(map[Source]bool, len(c.state.Seen))
	for k, v := range c.state.Seen {
		out.Seen[k] = v
	}
	return out
}
