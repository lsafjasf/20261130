package audit

// Manifest is the auditable record of a VFX conform round-trip. Stages are
// ordered oldest to newest; every stage is a snapshot of the layer stack and
// the render fingerprint at that point in time.
type Manifest struct {
	Version   int       `json:"version"`
	Shot      Shot      `json:"shot"`
	Sources   []Source  `json:"sources"`
	Stages    []Stage   `json:"stages"`
	Archives  []Archive `json:"archives,omitempty"`
	Threshold Threshold `json:"threshold,omitempty"`
}

type Shot struct {
	ID         string `json:"id"`
	StartFrame int    `json:"start_frame"`
	EndFrame   int    `json:"end_frame"`
	FrameRate  string `json:"frame_rate"`
	Width      int    `json:"width,omitempty"`
	Height     int    `json:"height,omitempty"`
}

type Source struct {
	ID          string   `json:"id"`
	Path        string   `json:"path,omitempty"`
	Kind        string   `json:"kind,omitempty"`
	SHA256      string   `json:"sha256,omitempty"`
	FrameCount  int      `json:"frame_count,omitempty"`
	Width       int      `json:"width,omitempty"`
	Height      int      `json:"height,omitempty"`
	DerivedFrom []string `json:"derived_from,omitempty"`
	Note        string   `json:"note,omitempty"`
}

type Stage struct {
	ID        string     `json:"id"`
	Operation string     `json:"operation,omitempty"`
	Tool      string     `json:"tool,omitempty"`
	At        string     `json:"at,omitempty"`
	Layers    []Layer    `json:"layers"`
	Render    *Render    `json:"render,omitempty"`
	Preserved *Preserved `json:"preserved,omitempty"`
	Note      string     `json:"note,omitempty"`
}

type Layer struct {
	ID            string      `json:"id"`
	Name          string      `json:"name,omitempty"`
	Kind          string      `json:"kind,omitempty"`
	Source        string      `json:"source,omitempty"`
	InFrame       int         `json:"in_frame,omitempty"`
	OutFrame      int         `json:"out_frame,omitempty"`
	Retime        string      `json:"retime,omitempty"`
	Masks         []Mask      `json:"masks,omitempty"`
	Stabilizer    *Stabilizer `json:"stabilizer,omitempty"`
	Effects       []Effect    `json:"effects,omitempty"`
	Transform     *Transform  `json:"transform,omitempty"`
	Opacity       *float64    `json:"opacity,omitempty"`
	Blend         string      `json:"blend,omitempty"`
	FlattenedFrom []string    `json:"flattened_from,omitempty"`
	MergedFrom    []string    `json:"merged_from,omitempty"`
	Enabled       *bool       `json:"enabled,omitempty"`
	Note          string      `json:"note,omitempty"`
}

type Mask struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind,omitempty"`
	Points    [][]float64    `json:"points,omitempty"`
	Feather   float64        `json:"feather,omitempty"`
	Opacity   float64        `json:"opacity,omitempty"`
	Invert    bool           `json:"invert,omitempty"`
	Keyframes []MaskKeyframe `json:"keyframes,omitempty"`
	Note      string         `json:"note,omitempty"`
}

type MaskKeyframe struct {
	Frame   int         `json:"frame"`
	Points  [][]float64 `json:"points,omitempty"`
	Feather float64     `json:"feather,omitempty"`
	Opacity float64     `json:"opacity,omitempty"`
	Invert  bool        `json:"invert,omitempty"`
}

type Stabilizer struct {
	Enabled            bool                 `json:"enabled"`
	Method             string               `json:"method,omitempty"`
	Smoothness         float64              `json:"smoothness,omitempty"`
	CropScale          float64              `json:"crop_scale,omitempty"`
	TrackingDataSHA256 string               `json:"tracking_data_sha256,omitempty"`
	Keyframes          []StabilizerKeyframe `json:"keyframes,omitempty"`
	Note               string               `json:"note,omitempty"`
}

type StabilizerKeyframe struct {
	Frame    int     `json:"frame"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Rotation float64 `json:"rotation,omitempty"`
	Scale    float64 `json:"scale,omitempty"`
}

type Effect struct {
	ID      string         `json:"id"`
	Type    string         `json:"type"`
	Enabled *bool          `json:"enabled,omitempty"`
	Params  map[string]any `json:"params,omitempty"`
	Note    string         `json:"note,omitempty"`
}

type Transform struct {
	X       float64 `json:"x,omitempty"`
	Y       float64 `json:"y,omitempty"`
	Scale   float64 `json:"scale,omitempty"`
	Rotate  float64 `json:"rotate,omitempty"`
	AnchorX float64 `json:"anchor_x,omitempty"`
	AnchorY float64 `json:"anchor_y,omitempty"`
}

type Render struct {
	SHA256          string   `json:"sha256,omitempty"`
	FrameHashes     []string `json:"frame_hashes,omitempty"`
	Width           int      `json:"width,omitempty"`
	Height          int      `json:"height,omitempty"`
	FrameCount      int      `json:"frame_count,omitempty"`
	ComparedTo      string   `json:"compared_to,omitempty"`
	MAE             *float64 `json:"mae,omitempty"`
	ChangedFraction *float64 `json:"changed_fraction,omitempty"`
	Verdict         string   `json:"verdict,omitempty"`
	Note            string   `json:"note,omitempty"`
}

type Preserved struct {
	Project bool   `json:"project"`
	Path    string `json:"path,omitempty"`
	SHA256  string `json:"sha256,omitempty"`
	Note    string `json:"note,omitempty"`
}

type Archive struct {
	ID       string   `json:"id"`
	Kind     string   `json:"kind"`
	Stage    string   `json:"stage,omitempty"`
	Path     string   `json:"path,omitempty"`
	SHA256   string   `json:"sha256,omitempty"`
	Captures []string `json:"captures,omitempty"`
	Layers   []Layer  `json:"layers,omitempty"`
	Note     string   `json:"note,omitempty"`
}

type Threshold struct {
	MAE             float64 `json:"mae,omitempty"`
	ChangedFraction float64 `json:"changed_fraction,omitempty"`
}
