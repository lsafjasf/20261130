package bounceaudit

import (
	"math"
	"strconv"
	"testing"
)

func TestRealtimeAndOfflineBounceAreBitExact(t *testing.T) {
	cfg := DefaultConfig()
	src := ProgramMaterial(160)
	sizes := []int{1, 2, 3, 5, 7, 8, 11, 16, 31, 64, 257}

	for _, realtimeBlock := range sizes {
		for _, offlineBuffer := range sizes {
			name := "realtime_" + strconv.Itoa(realtimeBlock) + "_offline_" + strconv.Itoa(offlineBuffer)
			t.Run(name, func(t *testing.T) {
				report, err := Audit(src, cfg, realtimeBlock, offlineBuffer)
				if err != nil {
					t.Fatal(err)
				}
				if diff := report.FirstDifference; diff.Found {
					t.Fatalf("first difference at %d: realtime=%g offline=%g lengthOnly=%v",
						diff.Index, diff.Left, diff.Right, diff.LengthOnly)
				}
				if report.Realtime.Final != report.Offline.Final {
					t.Fatalf("final plugin state differs: realtime=%+v offline=%+v",
						report.Realtime.Final, report.Offline.Final)
				}
				if !report.Exact {
					t.Fatal("corrected render was not reported exact")
				}
			})
		}
	}
}

func TestBoundaryStatesMatchAtEverySharedCallback(t *testing.T) {
	cfg := DefaultConfig()
	src := ProgramMaterial(160)

	report, err := Audit(src, cfg, 9, 9)
	if err != nil {
		t.Fatal(err)
	}
	if !report.BoundaryStateEqual {
		t.Fatal("plugin state diverged at a callback/buffer boundary")
	}
	if len(report.Realtime.Boundaries) != len(report.Offline.Boundaries) {
		t.Fatal("boundary snapshots were not comparable")
	}
}

func TestExportBoundaryContainsLatencyAndTail(t *testing.T) {
	cfg := DefaultConfig()
	src := ProgramMaterial(160)
	timeline := cfg.Timeline(len(src))

	report, err := Audit(src, cfg, 13, 17)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Realtime.Samples) != timeline.TailEnd {
		t.Fatalf("render length = %d, want %d", len(report.Realtime.Samples), timeline.TailEnd)
	}
	for i := 0; i < timeline.LatencySamples; i++ {
		if math.Float64bits(report.Realtime.Samples[i]) != math.Float64bits(0) {
			t.Fatalf("latency sample %d is not silent: %g", i, report.Realtime.Samples[i])
		}
	}
	sourceStats := Measure(src)
	if got, want := report.RealtimeStats.FirstNonZero, sourceStats.FirstNonZero+cfg.Latency; got != want {
		t.Fatalf("first audible sample = %d, want source onset %d + latency %d = %d",
			got, sourceStats.FirstNonZero, cfg.Latency, want)
	}
	if report.RealtimeStats.LastNonZero <= timeline.SourceEnd {
		t.Fatalf("tail was truncated: last nonzero=%d sourceEnd=%d",
			report.RealtimeStats.LastNonZero, timeline.SourceEnd)
	}
	if report.RealtimeStats.LastNonZero >= len(report.Realtime.Samples)-1 {
		t.Fatalf("tail did not drain: last nonzero=%d render end=%d",
			report.RealtimeStats.LastNonZero, len(report.Realtime.Samples))
	}
}

func TestLegacyBounceExposesFirstSampleDifference(t *testing.T) {
	cfg := DefaultConfig()
	src := ProgramMaterial(160)

	fixed, err := RenderRealtime(src, cfg, 16)
	if err != nil {
		t.Fatal(err)
	}
	legacy, err := LegacyBounce(src, cfg, 16)
	if err != nil {
		t.Fatal(err)
	}
	diff := FirstDifference(fixed.Samples, legacy.Samples)
	if !diff.Found {
		t.Fatal("legacy bounce unexpectedly matched the realtime render")
	}
	if diff.Index <= 0 {
		t.Fatalf("first difference should be after the all-zero prefix, got %d", diff.Index)
	}
	if len(legacy.Samples) != len(src) {
		t.Fatalf("legacy export length = %d, want source length %d", len(legacy.Samples), len(src))
	}
	if legacy.Final == fixed.Final {
		t.Fatal("legacy per-buffer reset left the same final plugin state")
	}
}

func TestUndrainedTailIsRejected(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Tail = cfg.Latency + cfg.EchoDelay - 1
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected an undersized tail to be rejected")
	}
}
