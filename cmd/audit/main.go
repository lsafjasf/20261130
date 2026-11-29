package main

import (
	"flag"
	"fmt"
	"log"
	"math"

	"bounceaudit"
)

func main() {
	sourceSamples := flag.Int("samples", 192, "number of source samples")
	realtimeBlock := flag.Int("realtime-block", 16, "realtime callback block size")
	offlineBuffer := flag.Int("offline-buffer", 16, "offline bounce buffer size")
	flag.Parse()

	cfg := bounceaudit.DefaultConfig()
	src := bounceaudit.ProgramMaterial(*sourceSamples)
	report, err := bounceaudit.Audit(src, cfg, *realtimeBlock, *offlineBuffer)
	if err != nil {
		log.Fatal(err)
	}
	legacy, err := bounceaudit.LegacyBounce(src, cfg, *offlineBuffer)
	if err != nil {
		log.Fatal(err)
	}
	legacyDiff := bounceaudit.FirstDifference(report.Realtime.Samples, legacy.Samples)
	legacyStats := bounceaudit.Measure(legacy.Samples)

	fmt.Println("== timeline ==")
	fmt.Printf("source=%d latency=%d tail=%d render=%d\n",
		report.Timeline.SourceEnd, report.Timeline.LatencySamples,
		report.Timeline.TailSamples, report.Timeline.TailEnd)
	fmt.Printf("source_end=%d latency_end=%d tail_end=%d\n",
		report.Timeline.SourceEnd, report.Timeline.LatencyEnd, report.Timeline.TailEnd)

	fmt.Println("\n== legacy bounce ==")
	printStats("realtime", report.RealtimeStats)
	printStats("legacy", legacyStats)
	fmt.Printf("loudness delta=%+.3f dB\n", bounceaudit.LoudnessDeltaDB(report.RealtimeStats, legacyStats))
	printDifference(legacyDiff)
	fmt.Printf("endpoint state realtime=%+v legacy=%+v equal=%v\n",
		report.Realtime.Final, legacy.Final, report.Realtime.Final == legacy.Final)

	fmt.Println("\n== corrected bounce ==")
	printStats("realtime", report.RealtimeStats)
	printStats("offline", report.OfflineStats)
	printDifference(report.FirstDifference)
	fmt.Printf("endpoint state realtime=%+v offline=%+v equal=%v\n",
		report.Realtime.Final, report.Offline.Final, report.FinalStateEqual)
	fmt.Printf("boundary states equal=%v exact=%v\n", report.BoundaryStateEqual, report.Exact)
}

func printStats(label string, stats bounceaudit.Stats) {
	fmt.Printf("%-8s samples=%d peak=%.6f rms=%.6f first_nonzero=%d last_nonzero=%d\n",
		label, stats.Samples, stats.Peak, stats.RMS, stats.FirstNonZero, stats.LastNonZero)
}

func printDifference(diff bounceaudit.Difference) {
	if !diff.Found {
		fmt.Println("first difference=none")
		return
	}
	left := valueOrMissing(diff.Left, diff.LeftExists)
	right := valueOrMissing(diff.Right, diff.RightExists)
	fmt.Printf("first difference=index %d realtime=%s bounce=%s length_only=%v\n",
		diff.Index, left, right, diff.LengthOnly)
}

func valueOrMissing(value float64, exists bool) string {
	if !exists {
		return "<missing>"
	}
	if math.IsNaN(value) {
		return "NaN"
	}
	return fmt.Sprintf("%.9f", value)
}
