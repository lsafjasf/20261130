package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"replaygate"
)

func main() {
	scenarioPath := flag.String("scenario", "", "scenario JSON path; omit to run the built-in goal replay demo")
	pretty := flag.Bool("pretty", true, "indent JSON output")
	flag.Parse()

	scenario, err := loadScenario(*scenarioPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "replaygate: %v\n", err)
		os.Exit(1)
	}
	result, err := replaygate.RunScenario(scenario)
	if err != nil {
		fmt.Fprintf(os.Stderr, "replaygate: %v\n", err)
		os.Exit(1)
	}

	encoder := json.NewEncoder(os.Stdout)
	if *pretty {
		encoder.SetIndent("", "  ")
	}
	if err := encoder.Encode(result); err != nil {
		fmt.Fprintf(os.Stderr, "replaygate: encode result: %v\n", err)
		os.Exit(1)
	}
}

func loadScenario(path string) (replaygate.Scenario, error) {
	if path == "" {
		return demoScenario(), nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return replaygate.Scenario{}, fmt.Errorf("read scenario: %w", err)
	}
	var scenario replaygate.Scenario
	if err := json.Unmarshal(data, &scenario); err != nil {
		return replaygate.Scenario{}, fmt.Errorf("decode scenario: %w", err)
	}
	return scenario, nil
}

func demoScenario() replaygate.Scenario {
	tolerance := int64(replaygate.DefaultToleranceFrames)
	in1200, in1201 := int64(1200), int64(1201)
	out1319, out1320 := int64(1319), int64(1320)
	return replaygate.Scenario{
		ToleranceFrames: &tolerance,
		Operations: []replaygate.Operation{
			{Op: "trigger", EventID: "goal-2026-11-30", In: &in1200, Out: &out1320, OperatorID: "auto"},
			{Op: "trigger", EventID: "goal-2026-11-30", In: &in1201, Out: &out1320, OperatorID: "auto"},
			{Op: "trigger", EventID: "goal-2026-11-30", In: &in1200, Out: &out1319, OperatorID: "auto"},
			{Op: "clip", EventID: "goal-2026-11-30", ClipID: "clip-a", In: &in1201, Out: &out1320},
			{Op: "clip", EventID: "goal-2026-11-30", ClipID: "clip-b", In: &in1200, Out: &out1320},
			{Op: "clip", EventID: "goal-2026-11-30", ClipID: "clip-c", In: &in1200, Out: &out1319},
			{Op: "select", EventID: "goal-2026-11-30", ClipID: "clip-b", OperatorID: "director-1"},
			{Op: "clip", EventID: "goal-2026-11-30", ClipID: "clip-late", In: &in1200, Out: &out1320},
			{Op: "trigger", EventID: "goal-2026-11-30", In: &in1201, Out: &out1319, OperatorID: "auto"},
		},
	}
}
