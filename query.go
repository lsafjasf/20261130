package replaygate

import (
	"sort"
	"strings"
)

// Event returns a copy-safe snapshot of one event.
func (g *Gate) Event(eventID string) (EventSnapshot, bool) {
	eventID = trimEventID(eventID)
	g.mu.Lock()
	defer g.mu.Unlock()

	ev := g.events[eventID]
	if ev == nil {
		return EventSnapshot{}, false
	}
	return snapshotEvent(ev), true
}

// Prepared returns the one clip currently intended for playout.
func (g *Gate) Prepared(eventID string) (PreparedReplay, bool) {
	eventID = trimEventID(eventID)
	g.mu.Lock()
	defer g.mu.Unlock()

	ev := g.events[eventID]
	if ev == nil || ev.preparedClipID == "" {
		return PreparedReplay{}, false
	}
	clip := ev.clips[ev.preparedClipID]
	if clip == nil {
		return PreparedReplay{}, false
	}
	prepared := PreparedReplay{
		EventID: ev.id,
		ClipID:  clip.clip.ClipID,
		Range:   clip.clip.Range,
		Manual:  ev.selection != nil,
	}
	if ev.selection != nil {
		prepared.LockedBy = ev.selection.OperatorID
	}
	return prepared, true
}

// Snapshot returns all events in stable order.
func (g *Gate) Snapshot() Snapshot {
	g.mu.Lock()
	defer g.mu.Unlock()

	ids := make([]string, 0, len(g.events))
	for id := range g.events {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	snapshot := Snapshot{
		Tolerance: g.tolerance,
		Events:    make([]EventSnapshot, 0, len(ids)),
		Prepared:  make([]PreparedReplay, 0, len(ids)),
	}
	for _, id := range ids {
		ev := g.events[id]
		snapshot.Events = append(snapshot.Events, snapshotEvent(ev))
		if ev.preparedClipID == "" {
			continue
		}
		clip := ev.clips[ev.preparedClipID]
		if clip == nil {
			continue
		}
		prepared := PreparedReplay{
			EventID: ev.id,
			ClipID:  clip.clip.ClipID,
			Range:   clip.clip.Range,
			Manual:  ev.selection != nil,
		}
		if ev.selection != nil {
			prepared.LockedBy = ev.selection.OperatorID
		}
		snapshot.Prepared = append(snapshot.Prepared, prepared)
	}
	return snapshot
}

func snapshotEvent(ev *eventState) EventSnapshot {
	out := EventSnapshot{
		EventID:               ev.id,
		TriggerCount:          ev.triggerCount,
		DuplicateTriggerCount: ev.duplicateTriggers,
		Revision:              ev.revision,
		PreparedClipID:        ev.preparedClipID,
		Locked:                ev.selection != nil,
		Manual:                ev.selection != nil,
		Groups:                make([]TriggerGroup, 0, len(ev.groups)),
		Clips:                 make([]Clip, 0, len(ev.clips)),
	}
	for _, id := range sortedGroupIDs(ev) {
		group := ev.groups[id]
		out.Groups = append(out.Groups, TriggerGroup{
			GroupID:      group.id,
			Range:        group.rng,
			TriggerCount: group.triggers,
			DispatchSeq:  group.dispatchSeq,
		})
	}
	for _, clip := range ev.clips {
		out.Clips = append(out.Clips, clip.clip)
	}
	sort.Slice(out.Clips, func(i, j int) bool {
		if out.Clips[i].AcceptedSeq != out.Clips[j].AcceptedSeq {
			return out.Clips[i].AcceptedSeq < out.Clips[j].AcceptedSeq
		}
		return out.Clips[i].ClipID < out.Clips[j].ClipID
	})
	if out.PreparedClipID != "" {
		if clip := ev.clips[out.PreparedClipID]; clip != nil {
			preparedRange := clip.clip.Range
			out.PreparedRange = &preparedRange
		}
	}
	if ev.selection != nil {
		selection := *ev.selection
		out.Selection = &selection
		out.LockedBy = selection.OperatorID
	}
	if len(ev.late) > 0 {
		out.LateResponses = append([]LateResponse(nil), ev.late...)
	}
	return out
}

func trimEventID(id string) string {
	return strings.TrimSpace(id)
}
