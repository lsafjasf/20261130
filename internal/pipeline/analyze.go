package pipeline

import "fmt"

// Hop names between consecutive stages, used in the latency table.
var HopNames = []string{
	"capture->sync_out",
	"sync_out->tile_in",
	"tile_in->tile_out",
	"tile_out->composited",
	"composited->displayed",
}

// HopStat aggregates one hop's latency for one tile.
type HopStat struct {
	Mean, Max float64 // seconds
}

// TileReport is the aligned, per-tile latency breakdown.
type TileReport struct {
	Tile       int
	Hops       []HopStat // len == NumStages-1
	Total      HopStat
	LateFrames int
	Dominant   string // hop contributing the largest mean share
	Blame      string // hop most responsible for late frames
}

// AlignFrames estimates each tile's sync-clock alignment and returns one
// alignment per tile. Offset is the minimum observed (local - reference)
// skew minus residencyFloor, the configured minimum frame-sync residency
// (buffer depth). Anchoring on the known floor keeps fixed pipeline delay
// out of the clock estimate. Drift is below the measurement floor at this
// run length and is reported as zero.
func AlignFrames(frames []Frame, tiles int, residencyFloor float64) []Alignment {
	minSkew := make([]float64, tiles)
	seen := make([]bool, tiles)
	for _, f := range frames {
		skew := f.Stamps[StageSyncOut] - f.Stamps[StageCapture]
		if !seen[f.Tile] || skew < minSkew[f.Tile] {
			minSkew[f.Tile] = skew
			seen[f.Tile] = true
		}
	}
	out := make([]Alignment, tiles)
	for t := 0; t < tiles; t++ {
		out[t] = Alignment{Offset: minSkew[t] - residencyFloor}
	}
	return out
}

// alignedStamps converts all of a frame's stamps to the reference timeline.
func alignedStamps(f Frame, al Alignment) [NumStages]float64 {
	var s [NumStages]float64
	s[StageCapture] = f.Stamps[StageCapture]
	s[StageSyncOut] = al.ToRef(f.Stamps[StageSyncOut])
	s[StageTileIn] = al.ToRef(f.Stamps[StageTileIn])
	s[StageTileOut] = al.ToRef(f.Stamps[StageTileOut])
	s[StageComposited] = f.Stamps[StageComposited]
	s[StageDisplayed] = f.Stamps[StageDisplayed]
	return s
}

// Analyze aligns all tile clocks and attributes latency per hop per tile.
// Late frames are blamed on the hop that most exceeded its nominal budget.
func Analyze(frames []Frame, cfg Config) []TileReport {
	alignments := AlignFrames(frames, cfg.Tiles, float64(cfg.SyncBufDepth)/cfg.FrameRate)
	fi := 1.0 / cfg.FrameRate
	budget := []float64{
		float64(cfg.SyncBufDepth+1) * fi, // capture->sync_out
		0,                                // sync_out->tile_in
		fi,                               // tile_in->tile_out
		fi,                               // tile_out->composited
		float64(cfg.DisplayQueue) * fi,   // composited->displayed
	}
	tiles := cfg.Tiles
	reports := make([]TileReport, tiles)
	blame := make([][]int, tiles)
	type acc struct {
		sum, max float64
		n        int
	}
	accs := make([][]acc, tiles)
	totAcc := make([]acc, tiles)
	for t := range accs {
		accs[t] = make([]acc, int(NumStages)-1)
		blame[t] = make([]int, int(NumStages)-1)
		reports[t].Tile = t
		reports[t].Hops = make([]HopStat, int(NumStages)-1)
	}
	for _, f := range frames {
		if f.Stamps[StageComposited] == 0 {
			continue // never composited (tail of run)
		}
		s := alignedStamps(f, alignments[f.Tile])
		if f.Late {
			reports[f.Tile].LateFrames++
		}
		var frameTotal float64
		worst, worstExcess := -1, 0.0
		for h := 0; h < int(NumStages)-1; h++ {
			d := s[h+1] - s[h]
			a := &accs[f.Tile][h]
			a.sum += d
			a.n++
			if d > a.max {
				a.max = d
			}
			frameTotal += d
			if f.Late {
				if excess := d - budget[h]; excess > worstExcess {
					worst, worstExcess = h, excess
				}
			}
		}
		if f.Late && worst >= 0 {
			blame[f.Tile][worst]++
		}
		ta := &totAcc[f.Tile]
		ta.sum += frameTotal
		ta.n++
		if frameTotal > ta.max {
			ta.max = frameTotal
		}
	}
	for t := range reports {
		best, bestMean := -1, -1.0
		for h := range accs[t] {
			a := accs[t][h]
			if a.n == 0 {
				continue
			}
			mean := a.sum / float64(a.n)
			reports[t].Hops[h] = HopStat{Mean: mean, Max: a.max}
			if mean > bestMean {
				bestMean, best = mean, h
			}
		}
		if totAcc[t].n > 0 {
			reports[t].Total = HopStat{Mean: totAcc[t].sum / float64(totAcc[t].n), Max: totAcc[t].max}
		}
		if best >= 0 {
			reports[t].Dominant = HopNames[best]
		}
		topBlame, topCount := -1, 0
		for h, c := range blame[t] {
			if c > topCount {
				topBlame, topCount = h, c
			}
		}
		if topBlame >= 0 {
			reports[t].Blame = HopNames[topBlame]
		}
	}
	return reports
}

// Diagnose returns a human-readable location of the dominant delay stage.
func (r TileReport) Diagnose() string {
	if r.LateFrames == 0 {
		return fmt.Sprintf("tile %d: no late frames; largest contributor is %q (healthy)",
			r.Tile, r.Dominant)
	}
	return fmt.Sprintf("tile %d: %d late frames blamed on %q (largest mean contributor: %q)",
		r.Tile, r.LateFrames, r.Blame, r.Dominant)
}
