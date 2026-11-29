package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	audiobus "github.com/lsafjasf/20261130"
)

func main() {
	scenarioPath := flag.String("scenario", "", "path to a JSON alignment scenario")
	outputFormat := flag.String("format", "text", "output format: text or json")
	flag.Parse()

	if *scenarioPath == "" {
		fmt.Fprintln(os.Stderr, "usage: audiobus-align -scenario <file.json> [-format text|json]")
		os.Exit(2)
	}
	data, err := os.ReadFile(*scenarioPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "read scenario: %v\n", err)
		os.Exit(2)
	}
	var scenario audiobus.Scenario
	if err := json.Unmarshal(data, &scenario); err != nil {
		fmt.Fprintf(os.Stderr, "decode scenario: %v\n", err)
		os.Exit(2)
	}
	report, err := audiobus.RunScenario(scenario)
	if err != nil {
		fmt.Fprintf(os.Stderr, "run scenario: %v\n", err)
		os.Exit(2)
	}

	switch *outputFormat {
	case "json":
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(report); err != nil {
			fmt.Fprintf(os.Stderr, "encode report: %v\n", err)
			os.Exit(2)
		}
	case "text":
		printText(report)
	default:
		fmt.Fprintf(os.Stderr, "unknown output format %q\n", *outputFormat)
		os.Exit(2)
	}
	if !report.Pass {
		os.Exit(1)
	}
}

func printText(report audiobus.ScenarioReport) {
	fmt.Printf(
		"%s %s: records=%d max_alignment=%.3f frames max_drift=%.3f frames max_seam=%.3f frames\n",
		upper(report.Status),
		report.Name,
		report.Records,
		report.MaxAlignmentErrorFrames,
		report.MaxCumulativeDriftFrames,
		report.MaxTransitionSeamFrames,
	)
	for _, segment := range report.BusSegments {
		fmt.Printf(
			"  %-7s %-18s segment=%d max=%.3f frames rms=%.3f drift=%+.6f ppm/%+.6f frames\n",
			segment.Bus,
			segment.Device,
			segment.Segment,
			segment.MaxAbsErrorFrames,
			segment.RMSAbsErrorFrames,
			segment.DriftPPM,
			segment.DriftFrames,
		)
	}
	for _, transition := range report.Transitions {
		fmt.Printf(
			"  transition %-6s frame=%.3f",
			transition.Kind,
			transition.AtFrame,
		)
		if transition.Bus != "" {
			fmt.Printf(" bus=%s device=%s", transition.Bus, transition.Device)
		}
		fmt.Printf(" seam=%.6f frames\n", transition.SeamErrorFrames)
	}
}

func upper(value string) string {
	if value == "" {
		return value
	}
	bytes := []byte(value)
	for index, char := range bytes {
		if char >= 'a' && char <= 'z' {
			bytes[index] = char - ('a' - 'A')
		}
	}
	return string(bytes)
}
