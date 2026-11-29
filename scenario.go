package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"

	"transitionguard/internal/engine"
)

// Scenario is the replayable input format. Each entry in Frames is one video
// frame; all presses in that entry arrive before the frame is stepped.
type Scenario struct {
	Name            string           `json:"name,omitempty"`
	FPS             int              `json:"fps,omitempty"`
	Program         engine.SourceID  `json:"program"`
	Preview         engine.SourceID  `json:"preview"`
	Sources         []ScenarioSource `json:"sources,omitempty"`
	DefaultDuration int              `json:"default_duration_frames,omitempty"`
	MaxQueue        int              `json:"max_queue,omitempty"`
	Frames          []FrameInput     `json:"frames"`
	Settle          *bool            `json:"settle,omitempty"`
	MaxSettleFrames int              `json:"max_settle_frames,omitempty"`
}

type ScenarioSource struct {
	ID     engine.SourceID `json:"id"`
	Name   string          `json:"name,omitempty"`
	Online *bool           `json:"online,omitempty"`
}

type FrameInput struct {
	Buttons []Press `json:"buttons"`
}

// Press is one physical button action. Transition presses carry a request;
// cancel presses carry either a request id or a bus selector.
type Press struct {
	ID        string          `json:"id,omitempty"`
	Button    engine.Button   `json:"button"`
	Request   *engine.Request `json:"request,omitempty"`
	CancelID  string          `json:"cancel_id,omitempty"`
	CancelBus engine.Bus      `json:"cancel_bus,omitempty"`
	Reason    string          `json:"reason,omitempty"`
}

// RunOptions controls post-script settling.
type RunOptions struct {
	Settle          bool
	MaxSettleFrames int
}

func loadScenario(path string) (Scenario, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Scenario{}, err
	}
	var sc Scenario
	if err := json.Unmarshal(data, &sc); err != nil {
		return Scenario{}, fmt.Errorf("parse %s: %w", path, err)
	}
	return sc, nil
}

func runScenario(sc Scenario, opts RunOptions) (engine.Report, error) {
	cfg, err := scenarioConfig(sc)
	if err != nil {
		return engine.Report{}, err
	}
	e, err := engine.New(cfg)
	if err != nil {
		return engine.Report{}, err
	}

	for frameIndex, frame := range sc.Frames {
		for pressIndex, press := range frame.Buttons {
			if err := applyPress(e, press); err != nil {
				return engine.Report{}, fmt.Errorf("frame %d press %d: %w", frameIndex, pressIndex, err)
			}
		}
		e.Step()
	}

	if opts.Settle {
		maxFrames := opts.MaxSettleFrames
		if maxFrames <= 0 {
			maxFrames = 10000
		}
		for i := 0; i < maxFrames; i++ {
			snap := e.Snapshot()
			if snap.EngineState == "idle" && len(snap.Queue) == 0 {
				break
			}
			e.Step()
		}
	}

	report := e.Report()
	report.Scenario = sc.Name
	report.FPS = sc.FPS
	if report.FPS == 0 {
		report.FPS = 25
	}
	return report, nil
}

func scenarioConfig(sc Scenario) (engine.Config, error) {
	if sc.Program == "" || sc.Preview == "" {
		return engine.Config{}, fmt.Errorf("scenario must set program and preview")
	}
	sources := make([]engine.Source, 0, len(sc.Sources)+2)
	seen := make(map[engine.SourceID]bool)
	for _, src := range sc.Sources {
		if src.ID == "" {
			return engine.Config{}, fmt.Errorf("source id must not be empty")
		}
		if seen[src.ID] {
			return engine.Config{}, fmt.Errorf("duplicate source %q", src.ID)
		}
		online := true
		if src.Online != nil {
			online = *src.Online
		}
		seen[src.ID] = true
		sources = append(sources, engine.Source{ID: src.ID, Name: src.Name, Online: online})
	}
	for _, id := range []engine.SourceID{sc.Program, sc.Preview} {
		if !seen[id] {
			sources = append(sources, engine.Source{ID: id, Online: true})
			seen[id] = true
		}
	}
	return engine.Config{
		Program:         sc.Program,
		Preview:         sc.Preview,
		Sources:         sources,
		DefaultDuration: sc.DefaultDuration,
		MaxQueue:        sc.MaxQueue,
	}, nil
}

func applyPress(e *engine.Engine, press Press) error {
	switch press.Button {
	case engine.ButtonProgramTransition, engine.ButtonPreviewTransition:
		req := engine.Request{}
		if press.Request != nil {
			req = *press.Request
		}
		bus := engine.BusProgram
		if press.Button == engine.ButtonPreviewTransition {
			bus = engine.BusPreview
		}
		if req.Bus != "" && req.Bus != bus {
			return fmt.Errorf("button %q does not match request bus %q", press.Button, req.Bus)
		}
		req.Bus = bus
		e.Submit(req)
	case engine.ButtonCancel:
		switch {
		case press.CancelID != "":
			e.Cancel(press.CancelID, press.Reason)
		case press.CancelBus != "":
			if !press.CancelBus.Valid() {
				return fmt.Errorf("invalid cancel bus %q", press.CancelBus)
			}
			e.CancelBus(press.CancelBus, press.Reason)
		default:
			e.Cancel("", press.Reason)
		}
	default:
		return fmt.Errorf("unknown button %q", press.Button)
	}
	return nil
}

func demoScenario() Scenario {
	settle := true
	return Scenario{
		Name:    "two simultaneous transition triggers",
		FPS:     25,
		Program: "cam1",
		Preview: "cam2",
		Sources: []ScenarioSource{
			{ID: "cam1", Name: "wide"},
			{ID: "cam2", Name: "close"},
			{ID: "cam3", Name: "graphics"},
		},
		Frames: []FrameInput{{
			Buttons: []Press{
				{
					Button: engine.ButtonProgramTransition,
					Request: &engine.Request{
						ID: "pgm-take", Kind: engine.KindMix,
						DurationFrames: 8, Operator: "director",
					},
				},
				{
					Button: engine.ButtonPreviewTransition,
					Request: &engine.Request{
						ID: "pvw-take", Kind: engine.KindMix,
						DurationFrames: 8, Operator: "director",
					},
				},
			},
		}},
		Settle:          &settle,
		MaxSettleFrames: 100,
	}
}

func writeJSON(w io.Writer, report engine.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
