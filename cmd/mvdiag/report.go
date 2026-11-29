package main

import (
	"fmt"
	"io"

	"multiview/internal/pipeline"
)

func writeReport(w io.Writer, cfg pipeline.Config, sim *pipeline.Sim, reports []pipeline.TileReport, aligns []pipeline.Alignment) {
	fmt.Fprintf(w, "seed=%d tiles=%d frames=%d rate=%.0f sync-buf=%d tile-service=%.2f display-queue=%d\n\n",
		cfg.Seed, cfg.Tiles, cfg.Frames, cfg.FrameRate, cfg.SyncBufDepth, cfg.TileService, cfg.DisplayQueue)
	fmt.Fprintln(w, "## Frame-sync clock alignment")
	pipeline.WriteClockTable(w, sim.SyncClocks(), aligns)
	fmt.Fprintln(w, "\n## Per-tile latency (mean/max ms per hop)")
	pipeline.WriteLatencyTable(w, reports)
	fmt.Fprintln(w, "\n## Diagnosis")
	for _, r := range reports {
		fmt.Fprintln(w, "-", r.Diagnose())
	}
}
