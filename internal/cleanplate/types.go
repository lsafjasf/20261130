// Package cleanplate audits VFX shot deliveries for usable textless plates.
//
// It intentionally does not treat a blurred, painted, or erased version of a
// burned-in frame as textless. A clean plate must have an independently clean
// provenance as well as matching shot and frame identity.
package cleanplate

// DeliveryKind describes what a delivered frame pair actually is.
type DeliveryKind string

const (
	KindTextless DeliveryKind = "textless"
	KindBurnedIn DeliveryKind = "burned_in"
	KindUnknown  DeliveryKind = "unknown"
)

// Provenance names the origin of a delivery. Only values in
// acceptedCleanProvenance are considered independently clean.
type Provenance string

const (
	ProvenanceCameraOriginal Provenance = "camera_original"
	ProvenanceCleanRender    Provenance = "vfx_clean_render"
	ProvenanceBurnedSource   Provenance = "burned_source"
	ProvenanceRetouched      Provenance = "retouched_burned_source"
	ProvenanceUnknown        Provenance = "unknown"
)

// Manifest is the audit input. Frame numbers are source frames, not seconds.
type Manifest struct {
	FrameRate string `json:"frame_rate,omitempty"`
	Shots     []Shot `json:"shots"`
}

// Shot is one conformed VFX shot and all delivered versions of its frames.
type Shot struct {
	ID             string     `json:"id"`
	ConformID      string     `json:"conform_id,omitempty"`
	HeadFrame      *int       `json:"head_frame,omitempty"`
	TailFrame      *int       `json:"tail_frame,omitempty"`
	Reference      FramePair  `json:"reference,omitempty"`
	OverlayRegions []Region   `json:"overlay_regions,omitempty"`
	Deliveries     []Delivery `json:"deliveries"`
}

// FramePair points at two still images, normally the conform head and tail.
type FramePair struct {
	Head string `json:"head,omitempty"`
	Tail string `json:"tail,omitempty"`
}

// Region is a pixel rectangle in the evaluated image. It is used only to
// report where differences occur; it never proves that an image is clean.
type Region struct {
	Name   string `json:"name"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

// Overlays records burn-ins that are visibly present in a delivery.
type Overlays struct {
	Subtitles bool `json:"subtitles,omitempty"`
	Logo      bool `json:"logo,omitempty"`
	Other     bool `json:"other,omitempty"`
}

func (o Overlays) present() bool {
	return o.Subtitles || o.Logo || o.Other
}

// Delivery is one candidate plate represented by head and tail frames.
//
// DerivedFrom and Operation are provenance declarations. Any non-clean
// derivation rejects the delivery even when the pictures look plausible:
// image similarity cannot turn an erased burn-in into an original clean plate.
type Delivery struct {
	Name        string       `json:"name"`
	ShotID      string       `json:"shot_id"`
	Kind        DeliveryKind `json:"kind"`
	Provenance  Provenance   `json:"provenance"`
	DerivedFrom string       `json:"derived_from,omitempty"`
	Operation   string       `json:"operation,omitempty"`
	HeadFrame   *int         `json:"head_frame,omitempty"`
	TailFrame   *int         `json:"tail_frame,omitempty"`
	Frames      FramePair    `json:"frames,omitempty"`
	Overlays    Overlays     `json:"overlays,omitempty"`
}
