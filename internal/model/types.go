// Package model defines the shared data contracts for measurements,
// configuration, and solver outputs.
package model

// Observation is one anchor measurement in linear scene light.
//
// Kind is "gray" (shared gray card), "skin" (face/skin patch), or
// "overlap" (shared content in an overlapping camera pair).
type Observation struct {
	Time     float64 `json:"time"`     // seconds from interview start
	Camera   string  `json:"camera"`   // camera id, e.g. "cam0"
	Kind     string  `json:"kind"`     // gray | skin | overlap
	AnchorID string  `json:"anchorId"` // shared identity of the tracked region
	R        float64 `json:"r"`        // linear mean
	G        float64 `json:"g"`        // linear mean
	B        float64 `json:"b"`        // linear mean
	Std      float64 `json:"std"`      // pooled within-patch std (linear)
	NPixels  int     `json:"nPixels"`  // sample count behind the mean
	// OtherCamera names the paired camera for overlap observations; the same
	// AnchorID+Time links the two sides of a pair.
	OtherCamera string `json:"otherCamera,omitempty"`
}

// MeasurementFile is the on-disk input format.
type MeasurementFile struct {
	Space        string        `json:"space"` // "linear" or "srgb"
	Cameras      []string      `json:"cameras"`
	Observations []Observation `json:"observations"`
}

// Weights tune the relative trust of each anchor family.
type Weights struct {
	Gray    float64 `json:"gray"`
	Skin    float64 `json:"skin"`
	Overlap float64 `json:"overlap"`
	Smooth2 float64 `json:"smooth2"` // second-difference temporal prior
	Smooth1 float64 `json:"smooth1"` // gentle first-difference prior
}

// SolveConfig controls an estimation run.
type SolveConfig struct {
	Weights       Weights `json:"weights"`
	HuberDelta    float64 `json:"huberDelta"`    // log-light residual scale
	IRLSIter      int     `json:"irlsIter"`      // reweighting passes
	MaxCGIter     int     `json:"maxCGIter"`     // conjugate-gradient cap
	CGTolerance   float64 `json:"cgTolerance"`   // relative residual tolerance
	NeutralTol    float64 `json:"neutralTol"`    // gray-card chroma tolerance
	KneeStart     float64 `json:"kneeStart"`     // linear level where LUT rolloff starts
	KneeSoftness  float64 `json:"kneeSoftness"`  // 0 = hard linear clip, higher = gentler
	LUTSize       int     `json:"lutSize"`       // entries per 1D LUT
	KeyframeEvery int     `json:"keyframeEvery"` // emit a LUT every N timeline rows
}

// DefaultConfig returns sensible defaults for a four-camera long interview.
func DefaultConfig() SolveConfig {
	return SolveConfig{
		Weights:       Weights{Gray: 3.0, Skin: 0.8, Overlap: 1.0, Smooth2: 4.0, Smooth1: 0.15},
		HuberDelta:    0.06,
		IRLSIter:      4,
		MaxCGIter:     2000,
		CGTolerance:   1e-9,
		NeutralTol:    0.08,
		KneeStart:     0.85,
		KneeSoftness:  0.25,
		LUTSize:       65,
		KeyframeEvery: 12,
	}
}

// NodeState is one camera's estimated drift at one timestamp.
type NodeState struct {
	Time       float64 `json:"time"`
	Camera     string  `json:"camera"`
	GainLogR   float64 `json:"gainLogR"`
	GainLogG   float64 `json:"gainLogG"`
	GainLogB   float64 `json:"gainLogB"`
	AEStops    float64 `json:"aeStops"`    // luminance drift in stops
	AWBRedX    float64 `json:"awbRedX"`    // red vs green drift in stops
	AWBBlueX   float64 `json:"awbBlueX"`   // blue vs green drift in stops
	Confidence float64 `json:"confidence"` // 0..1 anchor support at this node
}

// Correction is the inverse-gain curve applied in linear light.
type Correction struct {
	Time      float64 `json:"time"`
	Camera    string  `json:"camera"`
	MultR     float64 `json:"multR"`
	MultG     float64 `json:"multG"`
	MultB     float64 `json:"multB"`
	KneeStart float64 `json:"kneeStart"`
}

// Residual summarizes post-solve fit quality by anchor family.
type Residual struct {
	Kind     string  `json:"kind"`
	Count    int     `json:"count"`
	RMSStops float64 `json:"rmsStops"`
}

// SolveResult is the full estimation output.
type SolveResult struct {
	Cameras     []string       `json:"cameras"`
	Times       []float64      `json:"times"`
	Timeline    []NodeState    `json:"timeline"`
	Corrections []Correction   `json:"corrections"`
	Residuals   []Residual     `json:"residuals"`
	Config      SolveConfig    `json:"config"`
	AnchorCount map[string]int `json:"anchorCount"`
	Connected   bool           `json:"connected"`
}
