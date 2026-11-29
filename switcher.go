package main

import "container/heap"

// Event kinds processed by the simulation loop.
const (
	evCut = iota
	evCutback
	evComplete // a pending transition reaches its effective time
	evLinkDown
	evLinkExpire // hold grace period ends
	evLinkUp
)

type event struct {
	at     int64 // milliseconds
	kind   int
	bus    BusID
	source int           // target for evCut; snapshot for evLinkUp
	state  [numBuses]int // switcher state snapshot for resync
	seq    int
}

// eventQueue is a min-heap ordered by time, then insertion order.
type eventQueue []event

func (q eventQueue) Len() int { return len(q) }
func (q eventQueue) Less(i, j int) bool {
	if q[i].at != q[j].at {
		return q[i].at < q[j].at
	}
	return q[i].seq < q[j].seq
}
func (q eventQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *eventQueue) Push(x any)   { *q = append(*q, x.(event)) }
func (q *eventQueue) Pop() any {
	old := *q
	n := len(old)
	e := old[n-1]
	*q = old[:n-1]
	return e
}

// Config tunes the state machine.
type Config struct {
	Cameras int   // number of camera sources
	Latency int64 // ms between a cut command and the bus actually switching
	Hold    int64 // ms to keep last known tally after the link drops
}

// Snapshot is the observable state after processing one event.
type Snapshot struct {
	At    int64
	Link  LinkState
	Buses [numBuses]int // current output source per bus
	Lit   map[int]Color // camera -> tally color actually lit
	Note  string
}

// Switcher is the tally state machine.
type Switcher struct {
	cfg   Config
	buses [numBuses]bus
	link  LinkState
	queue eventQueue
	seq   int
	log   []Snapshot
}

func NewSwitcher(cfg Config) *Switcher {
	s := &Switcher{cfg: cfg}
	for b := range s.buses {
		s.buses[b].out = 1 // all buses start on camera 1
		s.buses[b].last = 1
	}
	return s
}

func (s *Switcher) push(e event) {
	e.seq = s.seq
	s.seq++
	heap.Push(&s.queue, e)
}

// Cut schedules a direct cut of a bus to a source at time at (ms).
func (s *Switcher) Cut(at int64, b BusID, src int) {
	s.push(event{at: at, kind: evCut, bus: b, source: src})
}

// Cutback schedules a cut of a bus back to its previous source.
func (s *Switcher) Cutback(at int64, b BusID) {
	s.push(event{at: at, kind: evCutback, bus: b})
}

// Disconnect drops the control link at time at.
func (s *Switcher) Disconnect(at int64) {
	s.push(event{at: at, kind: evLinkDown})
}

// Reconnect restores the link at time at; state is the switcher's
// actual per-bus output at that moment, used to resync.
func (s *Switcher) Reconnect(at int64, state [numBuses]int) {
	s.push(event{at: at, kind: evLinkUp, state: state})
}

// Run processes all queued events in time order and returns the
// snapshot taken after every event.
func (s *Switcher) Run() []Snapshot {
	for len(s.queue) > 0 {
		e := heap.Pop(&s.queue).(event)
		note := s.apply(e)
		s.log = append(s.log, Snapshot{
			At:    e.at,
			Link:  s.link,
			Buses: s.outputs(),
			Lit:   s.tally(),
			Note:  note,
		})
	}
	return s.log
}

func (s *Switcher) outputs() [numBuses]int {
	var out [numBuses]int
	for b := range s.buses {
		out[b] = s.buses[b].out
	}
	return out
}

// tally computes which cameras are truly lit right now.
//
// While the link is up, a camera is lit by every bus currently
// outputting it; a pending transition does not light the target until
// it completes, and the old camera stays lit until then. During the
// hold grace period the last known tally is kept. Once the hold
// expires the state is unknown and every light is dropped.
func (s *Switcher) tally() map[int]Color {
	lit := make(map[int]Color)
	if s.link == LinkDown {
		return lit
	}
	for b := BusID(0); b < numBuses; b++ {
		cam := s.buses[b].out
		if busColor[b] > lit[cam] {
			lit[cam] = busColor[b]
		}
	}
	return lit
}

// apply mutates state for one event and returns a human-readable note.
func (s *Switcher) apply(e event) string {
	switch e.kind {
	case evCut:
		return s.startCut(e.bus, e.source, e.at)
	case evCutback:
		target := s.buses[e.bus].last
		return s.startCut(e.bus, target, e.at)
	case evComplete:
		return s.complete(e.bus, e.source, e.at)
	case evLinkDown:
		s.link = LinkHold
		// In-flight transitions may or may not have happened; drop
		// them and resync on reconnect.
		for b := range s.buses {
			s.buses[b].pending = false
		}
		s.push(event{at: e.at + s.cfg.Hold, kind: evLinkExpire})
		return "link lost, holding last tally"
	case evLinkExpire:
		if s.link == LinkHold {
			s.link = LinkDown
			return "hold expired, tally unknown: all lights off"
		}
		return ""
	case evLinkUp:
		s.link = LinkUp
		for b := BusID(0); b < numBuses; b++ {
			if s.buses[b].out != e.state[b] {
				s.buses[b].last = s.buses[b].out
			}
			s.buses[b].out = e.state[b]
			s.buses[b].pending = false
		}
		return "link restored, resynced to switcher state"
	}
	return ""
}

// startCut begins a transition on a bus, superseding any in-flight one.
func (s *Switcher) startCut(b BusID, src int, at int64) string {
	if s.link != LinkUp {
		return "cut ignored: link down"
	}
	bus := &s.buses[b]
	if src == bus.out && !bus.pending {
		return "cut ignored: already on source"
	}
	bus.pending = true
	bus.pendTo = src
	bus.completeAt = at + s.cfg.Latency
	s.push(event{at: bus.completeAt, kind: evComplete, bus: b, source: src})
	return "cut issued: " + bus.String()
}

// complete applies a finished transition.
func (s *Switcher) complete(b BusID, src int, at int64) string {
	bus := &s.buses[b]
	if !bus.pending || bus.pendTo != src || bus.completeAt != at {
		return "" // superseded or canceled by link loss
	}
	bus.pending = false
	bus.last = bus.out
	bus.out = src
	return "cut effective: " + bus.String()
}
