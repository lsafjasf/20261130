package pipeline

import (
	"fmt"
	"io"
)

// WriteLatencyTable renders a reproducible per-tile latency table (ms).
func WriteLatencyTable(w io.Writer, reports []TileReport) {
	fmt.Fprintln(w, "| tile | capture→sync | sync→tile_in | tile queue | tile→comp | comp→display | total mean | total max | late frames | dominant hop |")
	fmt.Fprintln(w, "|---|---|---|---|---|---|---|---|---|---|---|")
	for _, r := range reports {
		fmt.Fprintf(w, "| %d | %s | %s | %s | %s | %s | %.2f | %.2f | %d | %s |\n",
			r.Tile,
			ms(r.Hops[0]), ms(r.Hops[1]), ms(r.Hops[2]), ms(r.Hops[3]), ms(r.Hops[4]),
			r.Total.Mean*1e3, r.Total.Max*1e3, r.LateFrames, r.Dominant)
	}
}

func ms(h HopStat) string {
	return fmt.Sprintf("%.2f/%.2f", h.Mean*1e3, h.Max*1e3)
}

// WriteClockTable renders true vs. estimated frame-sync clock parameters,
// so clock-alignment error is itself re-testable.
func WriteClockTable(w io.Writer, clocks []Clock, aligns []Alignment) {
	fmt.Fprintln(w, "| tile | offset ms (true) | offset ms (est) | drift ppm (true) | drift ppm (est) |")
	fmt.Fprintln(w, "|---|---|---|---|---|")
	for i := range clocks {
		fmt.Fprintf(w, "| %d | %.3f | %.3f | %.2f | %.2f |\n",
			i, clocks[i].Offset*1e3, aligns[i].Offset*1e3,
			clocks[i].DriftPPM, aligns[i].DriftPPM)
	}
}
