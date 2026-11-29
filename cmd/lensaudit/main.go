// Command lensaudit cross-references lens metadata with picture cuts and an
// external follow-focus log to find carried-over or mismatched lens
// parameters after lens swaps. Pure Go, no camera SDK.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"lensaudit/internal/audit"
)

func main() {
	metaPath := flag.String("meta", "", "lens metadata samples (JSON array)")
	cutsPath := flag.String("cuts", "", "picture cut points (JSON array)")
	ffPath := flag.String("ff", "", "external follow-focus log (JSON array)")
	format := flag.String("format", "text", "output format: text|json")
	cfg := audit.DefaultConfig()
	flag.Float64Var(&cfg.FocusRelTol, "focus-tol", cfg.FocusRelTol, "relative tolerance for focus distance")
	flag.Float64Var(&cfg.FocalAbsTolMM, "focal-tol-mm", cfg.FocalAbsTolMM, "absolute tolerance for focal length (mm)")
	flag.Float64Var(&cfg.AlignWindowS, "align-window", cfg.AlignWindowS, "max seconds to pair follow-focus entries with samples")
	flag.Float64Var(&cfg.CutWindowS, "cut-window", cfg.CutWindowS, "seconds around a cut treated as 'at the cut'")
	flag.Parse()

	if *metaPath == "" || *cutsPath == "" {
		fmt.Fprintln(os.Stderr, "usage: lensaudit -meta meta.json -cuts cuts.json [-ff followfocus.json] [-format text|json]")
		os.Exit(2)
	}

	samples, err := audit.LoadSamples(*metaPath)
	must(err)
	cuts, err := audit.LoadCuts(*cutsPath)
	must(err)
	var ff []audit.FollowFocusEntry
	if *ffPath != "" {
		ff, err = audit.LoadFollowFocus(*ffPath)
		must(err)
	}

	report := audit.Analyze(samples, cuts, ff, cfg)
	switch *format {
	case "json":
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		must(enc.Encode(report))
	case "text":
		audit.WriteText(os.Stdout, report)
	default:
		fmt.Fprintf(os.Stderr, "unknown format %q\n", *format)
		os.Exit(2)
	}
	if report.Summary[audit.CarriedOver]+report.Summary[audit.Mismatched] > 0 {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "lensaudit:", err)
		os.Exit(2)
	}
}
