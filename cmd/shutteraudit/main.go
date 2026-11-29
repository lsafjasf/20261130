package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"shutteraudit/internal/audit"
)

func main() {
	repo := flag.String("repo", ".", "repository root containing artifacts/")
	jsonOut := flag.String("json", "artifacts/shutter-report.json", "JSON report output path")
	txtOut := flag.String("txt", "artifacts/shutter-report.txt", "text report output path")
	flag.Parse()

	cfg := audit.TimingConfig{
		PlateFPS:        48,
		PlateShutterDeg: 270,
		CGFPS:           480,
		ConformFPS:      24,
		ConformShutter:  180,
		TargetFPS:       24,
		FirstFrame:      1001,
		FrameCount:      24,
	}
	shot := audit.Shot{ID: "SH030_CAM_A", Width: 240, Height: 135}

	maskDir := filepath.Join(*repo, "artifacts", "diagnostics", shot.ID)
	relPattern := filepath.Join("artifacts", "diagnostics", shot.ID)
	report, err := audit.BuildReport(cfg, shot, maskDir, relPattern)
	if err != nil {
		fmt.Fprintf(os.Stderr, "build report: %v\n", err)
		os.Exit(2)
	}

	if err := writeJSON(filepath.Join(*repo, *jsonOut), report); err != nil {
		fmt.Fprintf(os.Stderr, "write json: %v\n", err)
		os.Exit(2)
	}
	if err := audit.WriteText(filepath.Join(*repo, *txtOut), report); err != nil {
		fmt.Fprintf(os.Stderr, "write txt: %v\n", err)
		os.Exit(2)
	}

	fmt.Printf("wrote %s and %s (%d frames, overshutter %.3fx)\n",
		*jsonOut, *txtOut, report.Summary.FramesAnalyzed, report.Timing.OvershutterFactor)
}

func writeJSON(path string, report *audit.Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}
