package reanchor

import (
	"fmt"
	"math"
	"sort"
)

// Config controls matching thresholds. Zero values are replaced by defaults.
type Config struct {
	// HammingThreshold is the max bit distance for perceptual content matches.
	HammingThreshold int
	// MinResolveScore is the score an unambiguous candidate must reach.
	MinResolveScore float64
	// MinNearMissScore keeps plausible but weak candidates visible.
	MinNearMissScore float64
	// AmbiguityGap is the score gap under which two candidates are tied.
	AmbiguityGap float64
	// TimelineProximityWindow (frames) caps the old-position proximity signal.
	TimelineProximityWindow Frame
}

// DefaultConfig returns production defaults tuned for conservative matching:
// source time dominates, content confirms, legacy anchors only nudge.
func DefaultConfig() Config {
	return Config{
		HammingThreshold:        6,
		MinResolveScore:         0.75,
		MinNearMissScore:        0.35,
		AmbiguityGap:            0.10,
		TimelineProximityWindow: 12,
	}
}

func (c *Config) withDefaults() {
	d := DefaultConfig()
	if c.HammingThreshold <= 0 {
		c.HammingThreshold = d.HammingThreshold
	}
	if c.MinResolveScore <= 0 {
		c.MinResolveScore = d.MinResolveScore
	}
	if c.MinNearMissScore <= 0 {
		c.MinNearMissScore = d.MinNearMissScore
	}
	if c.AmbiguityGap <= 0 {
		c.AmbiguityGap = d.AmbiguityGap
	}
	if c.TimelineProximityWindow <= 0 {
		c.TimelineProximityWindow = d.TimelineProximityWindow
	}
}

// clipIndex gives O(1) lookup of old clips while deriving anchor source time.
func clipIndex(tl Timeline) map[string]Clip {
	idx := make(map[string]Clip, len(tl.Clips))
	for _, clip := range tl.Clips {
		idx[clip.ID] = clip
	}
	return idx
}

// enrichAnchor backfills source coordinates from the old timeline when the
// annotation only carries a legacy clip id / old timeline position.
func enrichAnchor(a Anchor, old map[string]Clip, trace *[]string) Anchor {
	out := a
	clip, ok := old[a.OldClipID]
	if !ok {
		if a.OldClipID != "" {
			*trace = append(*trace, fmt.Sprintf(
				"anchor: old clip %q no longer exists in old index; relying on stored anchor fields", a.OldClipID))
		}
		return out
	}
	if out.SourceID == "" {
		out.SourceID = clip.SourceID
	}
	if out.SourceFrame == 0 && clip.Duration() > 0 {
		pos := a.OldTimelineFrame - clip.TimelineIn
		if pos < 0 {
			pos = 0
		}
		if pos > clip.Duration() {
			pos = clip.Duration()
		}
		speed := clip.Speed
		if speed <= 0 {
			speed = 100
		}
		out.SourceFrame = clip.SourceIn + pos*Frame(speed)/100
		*trace = append(*trace, fmt.Sprintf(
			"anchor: derived source %s@%d from old clip %s timeline position %d",
			clip.SourceID, out.SourceFrame, clip.ID, a.OldTimelineFrame))
	}
	if out.FrameHash == "" && clip.ContentHash != "" {
		out.FrameHash = clip.ContentHash
	}
	return out
}

// evaluate scores one new clip against an annotation anchor. Every signal is
// recorded so reviewers can see exactly why a candidate ranked where it did.
func evaluate(clip Clip, a Anchor, cfg Config) (Candidate, ContentMatch) {
	cand := Candidate{ClipID: clip.ID, Track: clip.Track}
	score := 0.0

	sourceCovered := a.SourceID != "" && clip.SourceID == a.SourceID &&
		clip.ContainsSource(a.SourceFrame)
	if sourceCovered {
		score += WeightSourceExact
		cand.Signals = append(cand.Signals, Signal{
			Code: "source_exact",
			Message: fmt.Sprintf(
				"source range match: %s[%d,%d) contains source frame %d",
				clip.SourceID, clip.SourceIn, clip.SourceOut, a.SourceFrame),
			Weight: WeightSourceExact,
		})
		cand.Start = clip.MapToTimeline(a.SourceFrame)
	}

	match := CompareHash(a.FrameHash, clip.ContentHash, cfg.HammingThreshold)
	switch match {
	case ContentExact:
		score += WeightContentPercept
		cand.Signals = append(cand.Signals, Signal{
			Code: "content_exact",
			Message: fmt.Sprintf(
				"content fingerprint exact match (%s)", clip.ContentHash),
			Weight: WeightContentPercept,
		})
	case ContentPerceptual:
		w := WeightContentPercept * 0.7
		score += w
		cand.Signals = append(cand.Signals, Signal{
			Code: "content_perceptual",
			Message: fmt.Sprintf(
				"content fingerprint perceptually close (hash %s within hamming %d)",
				clip.ContentHash, cfg.HammingThreshold),
			Weight: w,
		})
	case ContentMismatch:
		cand.Conflicts = append(cand.Conflicts, fmt.Sprintf(
			"content conflict: annotation frame hash %s disagrees with clip %s hash %s",
			a.FrameHash, clip.ID, clip.ContentHash))
	case ContentAbsent:
	}

	if a.OldClipID != "" && clip.ID == a.OldClipID {
		score += WeightClipID
		cand.Signals = append(cand.Signals, Signal{
			Code:    "clip_id",
			Message: fmt.Sprintf("clip id preserved across revisions: %s", clip.ID),
			Weight:  WeightClipID,
		})
	}

	if a.OldTimelineFrame > 0 && sourceCovered {
		dist := abs64(int64(clip.TimelineIn) - int64(a.OldTimelineFrame))
		window := int64(cfg.TimelineProximityWindow)
		proximity := 1.0 - math.Min(1, float64(dist)/float64(window+1))
		w := WeightTimelineProx * proximity
		score += w
		if w > 0.01 {
			cand.Signals = append(cand.Signals, Signal{
				Code: "timeline_proximity",
				Message: fmt.Sprintf(
					"new timeline in %d is within %d frames of old position %d",
					clip.TimelineIn, dist, a.OldTimelineFrame),
				Weight: w,
			})
		}
	}

	if score > 1 {
		score = 1
	}
	cand.Score = roundScore(score)
	return cand, match
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

func roundScore(v float64) float64 {
	return math.Round(v*1000) / 1000
}

// sortCandidates ranks by score descending, then clip id for stable output.
func sortCandidates(cands []Candidate) {
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].Score != cands[j].Score {
			return cands[i].Score > cands[j].Score
		}
		return cands[i].ClipID < cands[j].ClipID
	})
}
