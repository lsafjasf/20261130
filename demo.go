package main

import "unifiedclock/clock"

// demoEvents simulates the reported bug: the director switches feeds and the
// newly selected feed lags behind, so its (older) timer values must not roll
// the unified clock backwards. It also includes duplicates and out-of-order
// arrivals on each source stream.
func demoEvents() []clock.Event {
	return []clock.Event{
		{Source: clock.SourceTiming, Seq: 1, MatchTimeMS: 60_000},
		{Source: clock.SourceTiming, Seq: 2, MatchTimeMS: 61_000},
		{Source: clock.SourceGraphics, Seq: 1, MatchTimeMS: 61_000}, // agrees: noop
		{Source: clock.SourceVideo, Seq: 1, MatchTimeMS: 60_500},    // late frame: stale
		{Source: clock.SourceTiming, Seq: 2, MatchTimeMS: 61_000},   // duplicate seq
		{Source: clock.SourceTiming, Seq: 3, MatchTimeMS: 62_000},
		// Director switches to a lagging graphics feed: 58s < 62s, must not regress.
		{Source: clock.SourceGraphics, Seq: 2, MatchTimeMS: 58_000},
		{Source: clock.SourceGraphics, Seq: 3, MatchTimeMS: 59_000},
		// The lagging feed catches up and overtakes.
		{Source: clock.SourceGraphics, Seq: 4, MatchTimeMS: 63_000},
		// Video frames arrive out of order.
		{Source: clock.SourceVideo, Seq: 3, MatchTimeMS: 63_500},
		{Source: clock.SourceVideo, Seq: 2, MatchTimeMS: 63_200}, // out-of-order seq
		{Source: clock.SourceVideo, Seq: 4, MatchTimeMS: 64_000},
	}
}
