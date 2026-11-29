package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"shadetrack/internal/extract"
)

func cmdExtract(args []string) error {
	fs := flag.NewFlagSet("extract", flag.ContinueOnError)
	manifestPath := fs.String("manifest", "", "ROI manifest JSON (required)")
	baseDir := fs.String("base", "", "base directory for relative frame paths")
	outPath := fs.String("out", "measurements.json", "output measurement JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *manifestPath == "" {
		return fmt.Errorf("extract requires -manifest")
	}
	manifest, err := extract.LoadManifest(*manifestPath)
	if err != nil {
		return err
	}
	measurements, err := extract.Run(manifest, *baseDir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
		return err
	}
	if err := writeJSON(*outPath, measurements); err != nil {
		return err
	}
	println("wrote", len(measurements.Observations), "observations to", *outPath)
	return nil
}
