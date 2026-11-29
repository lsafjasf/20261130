package main

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"

	"shadetrack/internal/model"
	"shadetrack/internal/synth"
	"shadetrack/internal/verify"
)

func evaluateTruth(res *model.SolveResult, truth []synth.Truth) (verify.Score, verify.Score, verify.Score) {
	return verify.Evaluate(res, truth)
}

// cmdDemo runs the complete synthetic pipeline and prints accuracy.
func cmdDemo(args []string) error {
	fs := flag.NewFlagSet("demo", flag.ContinueOnError)
	outDir := fs.String("out", "demo", "working/output directory")
	seed := fs.Int64("seed", 7, "RNG seed")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}
	rng := rand.New(rand.NewSource(*seed))
	ds := synth.Generate(rng, 25, 3600, true)
	measPath := filepath.Join(*outDir, "measurements.json")
	if err := writeJSON(measPath, ds.Measurements); err != nil {
		return err
	}
	truthPath := filepath.Join(*outDir, "truth.json")
	if err := writeJSON(truthPath, struct {
		Times []float64     `json:"times"`
		Truth []synth.Truth `json:"truth"`
	}{Times: ds.Times, Truth: ds.Truth}); err != nil {
		return err
	}
	solveDir := filepath.Join(*outDir, "out")
	res, err := runSolve(ds.Measurements, model.DefaultConfig(), solveDir)
	if err != nil {
		return err
	}
	ae, awbR, awbB := verify.Evaluate(res, ds.Truth)
	fmt.Println("ground-truth accuracy (drift relative to t0):")
	fmt.Println("  AE     ", ae)
	fmt.Println("  AWB R/G", awbR)
	fmt.Println("  AWB B/G", awbB)
	fmt.Println("artifacts in", solveDir)
	return nil
}
