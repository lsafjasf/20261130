package dk

// Point is a signed pixel coordinate or displacement.
type Point struct {
	X int `json:"X"`
	Y int `json:"Y"`
}

// Box is an inclusive pixel rectangle.
type Box struct {
	Min Point `json:"Min"`
	Max Point `json:"Max"`
}

// Empty reports whether the box is the zero sentinel used by the format.
func (b Box) Empty() bool {
	return b == Box{}
}

// Width returns the inclusive box width.
func (b Box) Width() int {
	if b.Empty() || b.Max.X < b.Min.X || b.Max.Y < b.Min.Y {
		return 0
	}
	return b.Max.X - b.Min.X + 1
}

// Height returns the inclusive box height.
func (b Box) Height() int {
	if b.Empty() || b.Max.X < b.Min.X || b.Max.Y < b.Min.Y {
		return 0
	}
	return b.Max.Y - b.Min.Y + 1
}

// Field is one interlaced field's fill/key state.
type Field struct {
	FrameNo       int      `json:"FrameNo"`
	FieldNo       int      `json:"FieldNo"`
	Parity        string   `json:"Parity"`
	FillPTS       int      `json:"FillPTS"`
	KeyPTS        int      `json:"KeyPTS"`
	TimingOffset  int      `json:"TimingOffset"`
	HalfFrame     bool     `json:"HalfFrame"`
	CropAligned   bool     `json:"CropAligned"`
	CropShift     Point    `json:"CropShift"`
	FillFGBBox    Box      `json:"FillFGBBox"`
	KeyBBox       Box      `json:"KeyBBox"`
	HasFillFG     bool     `json:"HasFillFG"`
	HasKey        bool     `json:"HasKey"`
	Coherent      bool     `json:"Coherent"`
	BBoxMismatch  Point    `json:"BBoxMismatch"`
	AlphaCoverage float64  `json:"AlphaCoverage"`
	EdgePixels    int      `json:"EdgePixels"`
	EdgeFlicker   bool     `json:"EdgeFlicker"`
	EarlyRelease  bool     `json:"EarlyRelease"`
	Held          bool     `json:"Held"`
	MissingKey    bool     `json:"MissingKey"`
	Flags         []string `json:"Flags"`
}

// Frame groups the two fields that belong to one output frame.
type Frame struct {
	FrameNo  int      `json:"FrameNo"`
	StartPTS int      `json:"StartPTS"`
	Fields   []Field  `json:"Fields"`
	Verdict  string   `json:"Verdict"`
	Flags    []string `json:"Flags"`
}

// Report is both the diagnostic input and the per-frame result.
type Report struct {
	Interlaced    bool    `json:"Interlaced"`
	Frames        []Frame `json:"Frames"`
	HalfFrames    int     `json:"HalfFrames"`
	EarlyReleases int     `json:"EarlyReleases"`
	EdgeFlickers  int     `json:"EdgeFlickers"`
	Incoherent    int     `json:"Incoherent"`
	CropDrift     int     `json:"CropDrift"`
	HeldFields    int     `json:"HeldFields"`
	MissingKeys   int     `json:"MissingKeys"`
}

const (
	FlagHalfFrame    = "HALF_FRAME"
	FlagMissingKey   = "MISSING_KEY"
	FlagEarlyRelease = "EARLY_RELEASE"
	FlagEdgeFlicker  = "EDGE_FLICKER"
	FlagKeyHeld      = "KEY_HELD"
	FlagAlphaRGB     = "ALPHA_RGB_MISMATCH"
	FlagCropDrift    = "CROP_DRIFT"
)
