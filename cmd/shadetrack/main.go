// Command shadetrack estimates relative AE/AWB shading drift across several
// matched cameras using shared gray cards, skin tones and image overlap, then
// emits correction curves, 1D LUTs, a drift timeline and an HTML report.
//
// Usage:
//
//	shadetrack synth    -out demo/ [-times 25] [-seed 7] [-gaps]
//	shadetrack extract  -manifest roi.json -base frames/ -out measurements.json
//	shadetrack solve    -in measurements.json -out out/ [-config cfg.json]
//	shadetrack verify   -in measurements.json -truth demo/truth.json -out out/
//	shadetrack demo     -out demo/
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"shadetrack/internal/model"
	"shadetrack/internal/output"
	"shadetrack/internal/solve"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "synth":
		err = cmdSynth(os.Args[2:])
	case "extract":
		err = cmdExtract(os.Args[2:])
	case "solve":
		err = cmdSolve(os.Args[2:])
	case "verify":
		err = cmdVerify(os.Args[2:])
	case "demo":
		err = cmdDemo(os.Args[2:])
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "shadetrack:", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `shadetrack - multi-camera shading drift tracker (Go stdlib only)

subcommands:
  synth    generate a synthetic 4-camera interview with ground truth
  extract  measure gray/skin/overlap patches from annotated PNG/JPEG frames
  solve    estimate drift and emit curves, LUTs, timeline and report
  verify   compare a solve against synthetic ground truth
  demo     run synth + solve + verify in one step
`)
}

func loadMeasurements(path string) (model.MeasurementFile, error) {
	var in model.MeasurementFile
	data, err := os.ReadFile(path)
	if err != nil {
		return in, err
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return in, fmt.Errorf("parse measurements: %w", err)
	}
	if in.Space == "srgb" {
		for i := range in.Observations {
			o := &in.Observations[i]
			o.R, o.G, o.B = srgbTriplet(o.R, o.G, o.B)
		}
		in.Space = "linear"
	}
	return in, nil
}

func loadConfig(path string) (model.SolveConfig, error) {
	cfg := model.DefaultConfig()
	if path == "" {
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("parse config: %w", err)
	}
	return cfg, nil
}

func runSolve(in model.MeasurementFile, cfg model.SolveConfig, outDir string) (*model.SolveResult, error) {
	res, warnings := solve.Run(in, cfg)
	if err := os.MkdirAll(filepath.Join(outDir, "luts"), 0o755); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(outDir, "corrections.json"), func(f *os.File) error {
		return output.WriteCorrectionsJSON(f, res)
	}); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(outDir, "drift_timeline.csv"), func(f *os.File) error {
		return output.WriteTimelineCSV(f, res)
	}); err != nil {
		return nil, err
	}
	if err := writeFile(filepath.Join(outDir, "report.html"), func(f *os.File) error {
		return output.WriteReport(f, res)
	}); err != nil {
		return nil, err
	}
	if err := writeKeyframeLUTs(res, outDir); err != nil {
		return nil, err
	}
	for _, w := range warnings {
		fmt.Fprintln(os.Stderr, "warning:", w)
	}
	printSummary(res)
	return res, nil
}

func cmdSolve(args []string) error {
	fs := flag.NewFlagSet("solve", flag.ContinueOnError)
	inPath := fs.String("in", "", "measurement JSON (required)")
	outDir := fs.String("out", "out", "output directory")
	cfgPath := fs.String("config", "", "optional solver config JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inPath == "" {
		return fmt.Errorf("solve requires -in")
	}
	in, err := loadMeasurements(*inPath)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	_, err = runSolve(in, cfg, *outDir)
	return err
}

func printSummary(res *model.SolveResult) {
	fmt.Printf("cameras=%d times=%d connected=%v\n", len(res.Cameras), len(res.Times), res.Connected)
	for _, r := range res.Residuals {
		fmt.Printf("  %-8s rows=%-5d rms=%.4f stops\n", r.Kind, r.Count, r.RMSStops)
	}
	if len(res.Times) > 0 {
		tEnd := res.Times[len(res.Times)-1]
		fmt.Println("end-of-interview correction multipliers:")
		for _, c := range res.Corrections {
			if c.Time == tEnd {
				fmt.Printf("  %s R=%.4f G=%.4f B=%.4f\n", c.Camera, c.MultR, c.MultG, c.MultB)
			}
		}
	}
}
