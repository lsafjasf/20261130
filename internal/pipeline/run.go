package pipeline

import "math"

// Run executes the simulation and returns every frame with its stamps.
// Frames are produced per tile; composition happens on reference ticks and
// consumes the newest available frame from each tile queue.
func (s *Sim) Run() []Frame {
	cfg := s.cfg
	fi := cfg.frameInterval()
	frames := make([]Frame, 0, cfg.Tiles*cfg.Frames)

	// Per-tile state.
	tileQueue := make([][]Frame, cfg.Tiles)
	syncPhase := make([]float64, cfg.Tiles) // next sync output tick (ref time)
	for t := 0; t < cfg.Tiles; t++ {
		syncPhase[t] = s.rng.Float64() * fi
	}

	for id := 0; id < cfg.Frames; id++ {
		for tile := 0; tile < cfg.Tiles; tile++ {
			f := Frame{ID: id, Tile: tile}
			// Capture: sources are not genlocked, so capture phase is
			// arbitrary within the frame interval (ref domain).
			tCap := float64(id)*fi + s.rng.Float64()*fi
			f.Stamps[StageCapture] = tCap

			// Frame sync: frame leaves on the sync's own tick after
			// SyncBufDepth frames of buffering, stamped in sync-local time.
			clk := s.syncs[tile]
			tReady := tCap + float64(cfg.SyncBufDepth)*fi
			for syncPhase[tile] < tReady {
				syncPhase[tile] += fi * (1 + clk.DriftPPM/1e6)
			}
			tSyncOutRef := syncPhase[tile]
			f.Stamps[StageSyncOut] = clk.ToLocal(tSyncOutRef)

			// Tile queue: FIFO serviced at TileService x real-time.
			tIn := tSyncOutRef
			f.Stamps[StageTileIn] = clk.ToLocal(tIn)
			tOut := tIn
			if n := len(tileQueue[tile]); n > 0 {
				prev := tileQueue[tile][n-1]
				prevOut := s.syncs[tile].ToRef(prev.Stamps[StageTileOut])
				tOut = math.Max(tIn, prevOut+fi/s.service[tile])
			}
			f.Stamps[StageTileOut] = clk.ToLocal(tOut)
			tileQueue[tile] = append(tileQueue[tile], f)
			frames = append(frames, f)
		}
	}

	// Compositor runs on reference ticks; each tick consumes the newest
	// frame per tile whose tile_out precedes the tick, then the display
	// queue presents DisplayQueue frames later.
	s.stampComposition(frames, tileQueue)
	return frames
}

func (s *Sim) stampComposition(frames []Frame, tileQueue [][]Frame) {
	cfg := s.cfg
	fi := cfg.frameInterval()
	head := make([]int, cfg.Tiles)
	for tick := 0; tick < cfg.Frames; tick++ {
		tComp := float64(tick) * fi
		for tile := 0; tile < cfg.Tiles; tile++ {
			q := tileQueue[tile]
			clk := s.syncs[tile]
			var pick = -1
			for head[tile] < len(q) {
				tOut := clk.ToRef(q[head[tile]].Stamps[StageTileOut])
				if tOut > tComp {
					break
				}
				pick = head[tile]
				head[tile]++
			}
			if pick < 0 {
				continue // no frame ready this tick; compositor repeats
			}
			idx := q[pick].ID*cfg.Tiles + tile
			frames[idx].Stamps[StageComposited] = tComp
			frames[idx].Stamps[StageDisplayed] = tComp + float64(cfg.DisplayQueue)*fi
			// Late = missed the composition tick reachable with nominal
			// pipeline depth (sync buffer + one quantization frame + one
			// queueing frame of slack).
			deadline := frames[idx].Stamps[StageCapture] + float64(cfg.SyncBufDepth+2)*fi
			if clk.ToRef(frames[idx].Stamps[StageTileOut]) > deadline {
				frames[idx].Late = true
			}
		}
	}
}
