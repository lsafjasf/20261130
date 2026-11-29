package pipeline

import "math/rand"

// Stage identifies a hop in the multiviewer pipeline.
type Stage int

const (
	StageCapture    Stage = iota // source frame capture (reference domain)
	StageSyncOut                 // frame sync output (sync-local clock)
	StageTileIn                  // tile queue enqueue (tile clock = sync clock)
	StageTileOut                 // tile queue dequeue (tile clock)
	StageComposited              // compositor tick that consumed the frame (ref)
	StageDisplayed               // display queue present (ref)
	NumStages
)

var stageNames = []string{
	"capture", "sync_out", "tile_in", "tile_out", "composited", "displayed",
}

func (s Stage) String() string { return stageNames[s] }

// Frame carries per-stage timestamps. Stamps written by sync/tile stages
// are in that tile's frame-sync clock domain; the rest are reference time.
type Frame struct {
	ID     int
	Tile   int
	Stamps [NumStages]float64
	Late   bool // arrived after its composition deadline
}

// Config describes one simulation run.
type Config struct {
	Tiles        int     // number of multiviewer tiles
	Frames       int     // frames per tile
	FrameRate    float64 // frames per second
	SyncBufDepth int     // frame sync buffer depth in frames
	TileService  float64 // tile queue service rate multiplier (1.0 = real-time)
	DisplayQueue int     // display queue depth in frames
	Seed         int64
}

func (c Config) frameInterval() float64 { return 1.0 / c.FrameRate }

// Sim is a deterministic multiviewer pipeline simulation.
type Sim struct {
	cfg     Config
	rng     *rand.Rand
	syncs   []Clock   // one free-running frame sync clock per tile
	service []float64 // per-tile queue service rate (x real-time)
}

func NewSim(cfg Config) *Sim {
	rng := rand.New(rand.NewSource(cfg.Seed))
	s := &Sim{cfg: cfg, rng: rng, syncs: make([]Clock, cfg.Tiles), service: make([]float64, cfg.Tiles)}
	for i := range s.syncs {
		s.syncs[i] = Clock{
			Offset:   (rng.Float64() - 0.5) * 2 * cfg.frameInterval(),
			DriftPPM: (rng.Float64() - 0.5) * 40, // ±20 ppm
		}
		// Tiles are not equally provisioned: ±6% around the configured rate.
		s.service[i] = cfg.TileService * (0.94 + 0.12*rng.Float64())
	}
	return s
}

// SyncClocks exposes the per-tile frame sync clocks (diagnostic aid).
func (s *Sim) SyncClocks() []Clock { return s.syncs }

// ServiceRates exposes the per-tile queue service rates (diagnostic aid).
func (s *Sim) ServiceRates() []float64 { return s.service }
