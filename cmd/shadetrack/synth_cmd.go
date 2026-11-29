package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"

	"shadetrack/internal/synth"
)

func cmdSynth(args []string) error {
	fs := flag.NewFlagSet("synth", flag.ContinueOnError)
	outDir := fs.String("out", "demo", "output directory")
	nTimes := fs.Int("times", 25, "number of sampled timestamps")
	duration := fs.Float64("duration", 3600, "interview duration in seconds")
	seed := fs.Int64("seed", 7, "RNG seed")
	gaps := fs.Bool("gaps", true, "include realistic anchor gaps and outliers")
	if err := fs.Parse(args); err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(*seed))
	ds := synth.Generate(rng, *nTimes, *duration, *gaps)
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	if err := writeJSON(filepath.Join(*outDir, "measurements.json"), ds.Measurements); err != nil {
		return err
	}
	truthDoc := struct {
		Times []float64     `json:"times"`
		Truth []synth.Truth `json:"truth"`
	}{Times: ds.Times, Truth: ds.Truth}
	if err := writeJSON(filepath.Join(*outDir, "truth.json"), truthDoc); err != nil {
		return err
	}
	fmt.Printf("wrote %d observations across %d timestamps to %s\n",
		len(ds.Measurements.Observations), len(ds.Times), filepath.Join(*outDir, "measurements.json"))
	return nil
}

func cmdVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	inPath := fs.String("in", "", "measurement JSON (required)")
	truthPath := fs.String("truth", "", "synthetic truth JSON (required)")
	outDir := fs.String("out", "out", "output directory (for config reuse)")
	cfgPath := fs.String("config", "", "optional solver config JSON")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *inPath == "" || *truthPath == "" {
		return fmt.Errorf("verify requires -in and -truth")
	}
	in, err := loadMeasurements(*inPath)
	if err != nil {
		return err
	}
	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		return err
	}
	truthData, err := os.ReadFile(*truthPath)
	if err != nil {
		return err
	}
	var truthDoc struct {
		Truth []synth.Truth `json:"truth"`
	}
	if err := json.Unmarshal(truthData, &truthDoc); err != nil {
		return fmt.Errorf("parse truth: %w", err)
	}
	res, err := runSolve(in, cfg, *outDir)
	if err != nil {
		return err
	}
	ae, awbR, awbB := evaluateTruth(res, truthDoc.Truth)
	fmt.Println("ground-truth accuracy (drift relative to t0):")
	fmt.Println("  AE   ", ae)
	fmt.Println("  AWB R/G", awbR)
	fmt.Println("  AWB B/G", awbB)
	return nil
}
