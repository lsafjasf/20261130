package clock

import "fmt"

// Source identifies an independent data feed.
type Source string

const (
	SourceTiming   Source = "timing"   // external timing events
	SourceGraphics Source = "graphics" // graphics layer
	SourceVideo    Source = "video"    // video frames
)

// Event is one observation reported by a source. Seq must be strictly
// increasing per source; MatchTimeMS is the source's view of the match clock.
type Event struct {
	Source      Source `json:"source"`
	Seq         uint64 `json:"seq"`
	MatchTimeMS int64  `json:"match_time_ms"`
}

// State is the authoritative unified clock state.
type State struct {
	MatchTimeMS int64             // unified match clock; never regresses
	LastSeq     map[Source]uint64 // high-water mark of consumed seq per source
	Seen        map[Source]bool
	Version     uint64 // bumped on every applied transition
}

// RejectReason explains why an event did not change state.
type RejectReason string

const (
	RejectDuplicate RejectReason = "duplicate" // seq already consumed
	RejectStale     RejectReason = "stale"     // match time older than unified clock
	RejectNoop      RejectReason = "noop"      // same value, idempotent
)

// Record is one output line: either an applied transition or a rejection.
type Record struct {
	Kind    string       `json:"kind"` // "transition" or "reject"
	Version uint64       `json:"version,omitempty"`
	Source  Source       `json:"source"`
	Seq     uint64       `json:"seq"`
	OldMS   int64        `json:"old_ms,omitempty"`
	NewMS   int64        `json:"new_ms"`
	Reason  RejectReason `json:"reason,omitempty"`
}

func (r Record) String() string {
	if r.Kind == "transition" {
		return fmt.Sprintf("TRANSITION v=%d source=%s seq=%d %dms -> %dms",
			r.Version, r.Source, r.Seq, r.OldMS, r.NewMS)
	}
	return fmt.Sprintf("REJECT source=%s seq=%d time=%dms reason=%s",
		r.Source, r.Seq, r.NewMS, r.Reason)
}
