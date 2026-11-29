package engine

import (
	"fmt"
	"sort"
	"sync"
)

const defaultDurationFrames = 12

type activeTransition struct {
	record      *RequestRecord
	fromProgram SourceID
	fromPreview SourceID
	to          SourceID
	elapsed     int
	duration    int
}

// Engine owns the single transition resource. Program and preview requests
// contend for the same owner slot; there is no code path that advances a
// second transition in parallel with the active one.
type Engine struct {
	mu sync.Mutex

	sources         map[SourceID]Source
	program         SourceID
	preview         SourceID
	defaultDuration int
	maxQueue        int

	nextFrame int
	nextSeq   int
	nextID    int
	nextPress int
	active    *activeTransition

	queue    []*RequestRecord
	requests map[string]*RequestRecord
	order    []*RequestRecord

	frameButtons   map[int]map[Button]bool
	frameEvents    map[int][]ButtonRecord
	frameConflicts map[int][]Conflict
	frameStarted   map[int][]string
	frameCompleted map[int][]string
	frameCancelled map[int][]string
	frameRejected  map[int][]string

	frames        []FrameRecord
	conflicts     []Conflict
	maxQueueDepth int
}

// New validates the initial buses and sources. An offline source is rejected
// up front because a transition controller cannot promise a non-black output
// from a bus that has no usable signal.
func New(cfg Config) (*Engine, error) {
	if cfg.Program == "" || cfg.Preview == "" {
		return nil, fmt.Errorf("program and preview sources are required")
	}
	if cfg.DefaultDuration < 0 {
		return nil, fmt.Errorf("default duration must not be negative")
	}
	if cfg.MaxQueue < 0 {
		return nil, fmt.Errorf("max queue must not be negative")
	}

	e := &Engine{
		sources:         make(map[SourceID]Source, len(cfg.Sources)),
		program:         cfg.Program,
		preview:         cfg.Preview,
		defaultDuration: cfg.DefaultDuration,
		maxQueue:        cfg.MaxQueue,
		requests:        make(map[string]*RequestRecord),
		frameButtons:    make(map[int]map[Button]bool),
		frameEvents:     make(map[int][]ButtonRecord),
		frameConflicts:  make(map[int][]Conflict),
		frameStarted:    make(map[int][]string),
		frameCompleted:  make(map[int][]string),
		frameCancelled:  make(map[int][]string),
		frameRejected:   make(map[int][]string),
	}
	if e.defaultDuration == 0 {
		e.defaultDuration = defaultDurationFrames
	}

	for _, src := range cfg.Sources {
		if src.ID == "" {
			return nil, fmt.Errorf("source id must not be empty")
		}
		if _, exists := e.sources[src.ID]; exists {
			return nil, fmt.Errorf("duplicate source %q", src.ID)
		}
		e.sources[src.ID] = src
	}
	if len(e.sources) == 0 {
		e.sources[e.program] = Source{ID: e.program, Online: true}
		e.sources[e.preview] = Source{ID: e.preview, Online: true}
	}

	for _, id := range []SourceID{e.program, e.preview} {
		src, ok := e.sources[id]
		if !ok {
			return nil, fmt.Errorf("bus source %q is not declared", id)
		}
		if !src.Online {
			return nil, fmt.Errorf("bus source %q is offline", id)
		}
	}
	return e, nil
}

func (e *Engine) online(id SourceID) bool {
	src, ok := e.sources[id]
	return ok && src.Online
}

func (e *Engine) frameNowLocked() int {
	return e.nextFrame
}

func (e *Engine) ensureButtonsLocked(frame int) map[Button]bool {
	buttons, ok := e.frameButtons[frame]
	if !ok {
		buttons = make(map[Button]bool, len(AllButtons))
		for _, b := range AllButtons {
			buttons[b] = false
		}
		e.frameButtons[frame] = buttons
	}
	return buttons
}

func (e *Engine) pressIDLocked(pressID string) string {
	if pressID != "" {
		return pressID
	}
	e.nextPress++
	return fmt.Sprintf("press-%d", e.nextPress)
}

func (e *Engine) recordButtonLocked(rec ButtonRecord) {
	buttons := e.ensureButtonsLocked(rec.Frame)
	if rec.Button != "" {
		buttons[rec.Button] = true
	}
	e.frameEvents[rec.Frame] = append(e.frameEvents[rec.Frame], rec)
}

func (e *Engine) recordConflictLocked(c Conflict) {
	e.frameConflicts[c.Frame] = append(e.frameConflicts[c.Frame], c)
	e.conflicts = append(e.conflicts, c)
}

func (e *Engine) recordStartedLocked(frame int, id string) {
	e.frameStarted[frame] = append(e.frameStarted[frame], id)
}

func (e *Engine) recordCompletedLocked(frame int, id string) {
	e.frameCompleted[frame] = append(e.frameCompleted[frame], id)
}

func (e *Engine) recordCancelledLocked(frame int, id string) {
	e.frameCancelled[frame] = append(e.frameCancelled[frame], id)
}

func (e *Engine) recordRejectedLocked(frame int, id string) {
	e.frameRejected[frame] = append(e.frameRejected[frame], id)
}

func intPtr(v int) *int {
	return &v
}

func copyIntPtr(v *int) *int {
	if v == nil {
		return nil
	}
	n := *v
	return &n
}

func copyRequestRecord(r *RequestRecord) RequestRecord {
	out := *r
	out.StartedFrame = copyIntPtr(r.StartedFrame)
	out.FinishedFrame = copyIntPtr(r.FinishedFrame)
	return out
}

func (e *Engine) queueItemsLocked() []QueueItem {
	items := make([]QueueItem, 0, len(e.queue))
	for i, rec := range e.queue {
		items = append(items, QueueItem{
			Position:       i + 1,
			RequestID:      rec.ID,
			Bus:            rec.Bus,
			Kind:           rec.Kind,
			SubmittedFrame: rec.SubmittedFrame,
		})
	}
	return items
}

func (e *Engine) snapshotLocked(frame int) Snapshot {
	snap := Snapshot{
		Frame:       frame,
		Program:     e.program,
		Preview:     e.preview,
		EngineState: "idle",
		Queue:       e.queueItemsLocked(),
	}
	if e.active != nil {
		a := e.active
		progress := float64(a.elapsed) / float64(a.duration)
		if progress > 1 {
			progress = 1
		}
		snap.EngineState = "active"
		snap.Active = &ActiveState{
			RequestID:      a.record.ID,
			Bus:            a.record.Bus,
			Kind:           a.record.Kind,
			FromProgram:    a.fromProgram,
			FromPreview:    a.fromPreview,
			To:             a.to,
			ElapsedFrames:  a.elapsed,
			DurationFrames: a.duration,
			Progress:       progress,
		}
		snap.Output = Output{
			From: a.fromProgram,
			To:   a.to,
			Mix:  progress,
		}
		snap.Black = !e.online(a.fromProgram) || !e.online(a.to)
		if !e.online(a.fromProgram) {
			snap.BlackReason = "transition_from_source_offline"
		} else if !e.online(a.to) {
			snap.BlackReason = "transition_target_offline"
		}
		return snap
	}

	snap.Output = Output{
		Source: e.program,
		From:   e.program,
		To:     e.program,
		Mix:    1,
		Black:  !e.online(e.program),
	}
	snap.Black = snap.Output.Black
	if snap.Black {
		snap.BlackReason = "program_source_offline"
	}
	return snap
}

// Snapshot returns the current state without advancing a frame.
func (e *Engine) Snapshot() Snapshot {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.snapshotLocked(e.nextFrame)
}

// Report returns an immutable copy of the audit trail.
func (e *Engine) Report() Report {
	e.mu.Lock()
	defer e.mu.Unlock()

	report := Report{
		Frames:    make([]FrameRecord, 0, len(e.frames)),
		Requests:  make([]RequestRecord, 0, len(e.order)),
		Conflicts: append([]Conflict{}, e.conflicts...),
	}
	for _, frame := range e.frames {
		report.Frames = append(report.Frames, cloneFrameRecord(frame))
	}
	sorted := append([]*RequestRecord(nil), e.order...)
	sort.SliceStable(sorted, func(i, j int) bool {
		return sorted[i].Sequence < sorted[j].Sequence
	})
	for _, rec := range sorted {
		report.Requests = append(report.Requests, copyRequestRecord(rec))
	}
	report.Summary = e.summaryLocked()
	return report
}

func (e *Engine) summaryLocked() Summary {
	s := Summary{
		Frames:        len(e.frames),
		Requests:      len(e.order),
		MaxQueueDepth: e.maxQueueDepth,
	}
	for _, frame := range e.frames {
		if frame.State.Black {
			s.BlackFrames++
		}
	}
	for _, rec := range e.order {
		switch rec.Status {
		case StatusCompleted:
			s.Completed++
		case StatusCancelled:
			s.Cancelled++
		case StatusRejected:
			s.Rejected++
		}
	}
	for _, c := range e.conflicts {
		if c.Resolution == "queued" {
			s.QueuedConflicts++
		}
	}
	return s
}

func cloneFrameRecord(frame FrameRecord) FrameRecord {
	out := frame
	out.Buttons = make(map[string]bool, len(frame.Buttons))
	for k, v := range frame.Buttons {
		out.Buttons[k] = v
	}
	out.ButtonEvents = eventsOrEmpty(frame.ButtonEvents)
	out.ButtonEvents = append([]ButtonRecord{}, out.ButtonEvents...)
	out.Started = append([]string{}, frame.Started...)
	out.Completed = append([]string{}, frame.Completed...)
	out.Cancelled = append([]string{}, frame.Cancelled...)
	out.Rejected = append([]string{}, frame.Rejected...)
	out.Conflicts = append([]Conflict{}, frame.Conflicts...)
	out.State.Queue = append([]QueueItem{}, frame.State.Queue...)
	if frame.State.Active != nil {
		active := *frame.State.Active
		out.State.Active = &active
	}
	return out
}
