package main

import (
	"flag"
	"fmt"
	"os"

	"reanchor"
)

func main() {
	oldPath := flag.String("old", "", "path to the old timeline JSON")
	newPath := flag.String("new", "", "path to the new timeline JSON")
	annotationsPath := flag.String("annotations", "", "path to director annotations JSON")
	outJSON := flag.String("out-json", "reanchor-report.json", "auditable JSON report output path")
	outText := flag.String("out-text", "reanchor-report.txt", "human-readable report output path")
	minScore := flag.Float64("min-score", 0, "override minimum resolve score (0 = engine default)")
	hamming := flag.Int("hamming", 0, "override perceptual hash Hamming threshold (0 = engine default)")
	flag.Parse()

	if *oldPath == "" || *newPath == "" || *annotationsPath == "" {
		fmt.Fprintln(os.Stderr, "usage: reanchor -old old.json -new new.json -annotations notes.json [-out-json f] [-out-text f]")
		os.Exit(2)
	}

	oldTL, err := reanchor.LoadTimeline(*oldPath)
	if err != nil {
		fatal(err)
	}
	newTL, err := reanchor.LoadTimeline(*newPath)
	if err != nil {
		fatal(err)
	}
	records, err := reanchor.LoadAnnotations(*annotationsPath)
	if err != nil {
		fatal(err)
	}

	cfg := reanchor.DefaultConfig()
	if *minScore > 0 {
		cfg.MinResolveScore = *minScore
	}
	if *hamming > 0 {
		cfg.HammingThreshold = *hamming
	}

	report := reanchor.Reanchor(oldTL, newTL, records, cfg)
	if err := reanchor.WriteJSONReport(*outJSON, report); err != nil {
		fatal(err)
	}
	if err := reanchor.WriteTextReport(*outText, report); err != nil {
		fatal(err)
	}

	fmt.Printf("re-anchored %d annotation(s): %d resolved, %d ambiguous, %d unmatched\n",
		len(report.Results), report.Resolved, report.Ambiguous, report.Unmatched)
	fmt.Printf("json report: %s\ntext report: %s\n", *outJSON, *outText)

	// Non-zero exit lets pipelines block on unresolved director notes.
	if report.Ambiguous > 0 || report.Unmatched > 0 {
		os.Exit(1)
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "reanchor:", err)
	os.Exit(1)
}
