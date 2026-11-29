package replaygate

import (
	"fmt"
	"sort"
	"strconv"
)

func makeGroupID(eventID string, r Range) string {
	return eventID + "@" + strconv.FormatInt(r.In, 10) + "-" + strconv.FormatInt(r.Out, 10)
}

func nearestGroup(ev *eventState, r Range, tolerance int64) *groupState {
	var best *groupState
	var bestDistance int64
	for _, id := range ev.groupOrder {
		candidate := ev.groups[id]
		if !r.withinTolerance(candidate.rng, tolerance) {
			continue
		}
		distance := r.distance(candidate.rng)
		if best == nil || distance < bestDistance || (distance == bestDistance && candidate.id < best.id) {
			best = candidate
			bestDistance = distance
		}
	}
	return best
}

func matchResponseGroup(ev *eventState, resp ClipResponse, tolerance int64) (*groupState, error) {
	if triggerID := resp.TriggerID; triggerID != "" {
		group := ev.groups[triggerID]
		if group == nil {
			return nil, fmt.Errorf("%w: %s", ErrUnknownTrigger, triggerID)
		}
		if !resp.Range.withinTolerance(group.rng, tolerance) {
			return nil, fmt.Errorf("%w: trigger=%s clip=%s range=%d-%d trigger_range=%d-%d",
				ErrRangeMismatch, triggerID, resp.ClipID,
				resp.Range.In, resp.Range.Out, group.rng.In, group.rng.Out)
		}
		return group, nil
	}

	group := nearestGroup(ev, resp.Range, tolerance)
	if group == nil {
		return nil, fmt.Errorf("%w: event=%s range=%d-%d", ErrRangeMismatch, ev.id, resp.Range.In, resp.Range.Out)
	}
	return group, nil
}

// bestCandidateID picks one prepared clip deterministically: closest to its
// trigger range first, then earliest arrival, then clip id.
func (ev *eventState) bestCandidateID() string {
	var best *clipState
	for clipID := range ev.candidates {
		candidate := ev.clips[clipID]
		if candidate == nil || !candidate.candidate {
			continue
		}
		if best == nil || betterClip(ev, candidate, best) {
			best = candidate
		}
	}
	if best == nil {
		return ""
	}
	return best.clip.ClipID
}

func betterClip(ev *eventState, a, b *clipState) bool {
	groupA := ev.groups[a.clip.GroupID]
	groupB := ev.groups[b.clip.GroupID]
	var distanceA, distanceB int64
	if groupA != nil {
		distanceA = a.clip.Range.distance(groupA.rng)
	}
	if groupB != nil {
		distanceB = b.clip.Range.distance(groupB.rng)
	}
	if distanceA != distanceB {
		return distanceA < distanceB
	}
	if a.clip.AcceptedSeq != b.clip.AcceptedSeq {
		return a.clip.AcceptedSeq < b.clip.AcceptedSeq
	}
	return a.clip.ClipID < b.clip.ClipID
}

func sortedGroupIDs(ev *eventState) []string {
	ids := make([]string, 0, len(ev.groups))
	for id := range ev.groups {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		left, right := ev.groups[ids[i]], ev.groups[ids[j]]
		if left.dispatchSeq != right.dispatchSeq {
			return left.dispatchSeq < right.dispatchSeq
		}
		return left.id < right.id
	})
	return ids
}
