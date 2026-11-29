package main

import (
	"flag"
	"fmt"
	"os"

	"multiview/internal/pipeline"
)

func main() {
	var cfg pipeline.Config
	var out string
	flag.IntVar(&cfg.Tiles, "tiles", 4, "number of multiviewer tiles")
	flag.IntVar(&cfg.Frames, "frames", 250, "frames per tile")
	flag.Float64Var(&cfg.FrameRate, "rate", 25, "frame rate (fps)")
	flag.IntVar(&cfg.SyncBufDepth, "sync-buf", 2, "frame sync buffer depth (frames)")
	flag.Float64Var(&cfg.TileService, "tile-service", 1.0, "tile queue service rate (x real-time)")
	flag.IntVar(&cfg.DisplayQueue, "display-queue", 1, "display queue depth (frames)")
	flag.Int64Var(&cfg.Seed, "seed", 1, "RNG seed (deterministic)")
	flag.StringVar(&out, "out", "", "also write tables to this markdown file")
	flag.Parse()

	sim := pipeline.NewSim(cfg)
	frames := sim.Run()
	floor := float64(cfg.SyncBufDepth) / cfg.FrameRate
	reports := pipeline.Analyze(frames, cfg)
	aligns := pipeline.AlignFrames(frames, cfg.Tiles, floor)

	writeReport(os.Stdout, cfg, sim, reports, aligns)
	if out != "" {
		f, err := os.Create(out)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer f.Close()
		writeReport(f, cfg, sim, reports, aligns)
	}
}
