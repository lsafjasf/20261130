package model

import "time"

// SlateRow is one continuity-report (场记报告) entry.
// Its native identity is scene + take; shot is the camera shot id the
// script supervisor logged and may be empty.
type SlateRow struct {
	Line     int
	RawScene string
	Scene    string // canonical scene id, see parse.NormalizeScene
	Take     int
	Shot     string
	At       time.Time
	HasTime  bool
	Notes    string
	Pickup   bool
}

func (s *SlateRow) ID() string { return "slate:L" + itoa(s.Line) }

// SoundRecord is one recording file. Scene/take are parsed from the
// filename, i.e. from the sound department's own numbering.
type SoundRecord struct {
	Line        int
	File        string
	RawScene    string
	Scene       string
	Take        int
	At          time.Time
	HasTime     bool
	DurationSec int
	Pickup      bool
}

func (s *SoundRecord) ID() string { return s.File }

// CameraClip is one camera clip labeled with the camera department's
// own shot id. Scene/take tags are optional metadata and may be wrong.
type CameraClip struct {
	Line     int
	Clip     string
	Shot     string
	Camera   string
	RawScene string
	Scene    string
	Take     int
	HasTake  bool
	At       time.Time
	HasTime  bool
	Pickup   bool
}

func (c *CameraClip) ID() string { return c.Clip }

type Confidence string

const (
	ConfidenceHigh   Confidence = "high"
	ConfidenceReview Confidence = "review"
)

type Status string

const (
	StatusAligned      Status = "aligned"
	StatusReview       Status = "review"
	StatusDuplicate    Status = "duplicate"
	StatusMissingSound Status = "missing_sound"
)

type Issue struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Alignment binds the three identity layers (scene, take, shot) for one
// slate row. Slices can hold more than one element (multi-camera,
// duplicate labels); such cases never stay high confidence.
type Alignment struct {
	Scene      string         `json:"scene"`
	Take       int            `json:"take"`
	Pickup     bool           `json:"pickup"`
	SlateIDs   []string       `json:"slate_ids"`
	SoundIDs   []string       `json:"sound_ids"`
	ShotIDs    []string       `json:"shot_ids"`
	ClipIDs    []string       `json:"clip_ids"`
	Confidence Confidence     `json:"confidence"`
	Status     Status         `json:"status"`
	Issues     []Issue        `json:"issues,omitempty"`
	Slate      *SlateRow      `json:"-"`
	Sounds     []*SoundRecord `json:"-"`
	Clips      []*CameraClip  `json:"-"`
}

type DuplicateGroup struct {
	Source  string   `json:"source"` // "slate" or "sound"
	Scene   string   `json:"scene"`
	Take    int      `json:"take"`
	Records []string `json:"records"`
	Reason  string   `json:"reason"`
}

type PickupEntry struct {
	Kind         string       `json:"kind"` // alignment | sound | clip
	Alignment    *Alignment   `json:"-"`
	Sound        *SoundRecord `json:"-"`
	Clip         *CameraClip  `json:"-"`
	AlignmentRef string       `json:"alignment_ref,omitempty"`
	SoundID      string       `json:"sound_id,omitempty"`
	ClipID       string       `json:"clip_id,omitempty"`
	Reason       string       `json:"reason"`
}

type SourceLabel struct {
	Source string `json:"source"`
	Label  string `json:"label"`
}

// SceneIdentity is layer 1: one canonical scene with every raw label
// observed across the three sources.
type SceneIdentity struct {
	Canonical string        `json:"canonical"`
	Base      string        `json:"base"` // numeric base, e.g. "2" for "2A"
	Labels    []SourceLabel `json:"labels"`
	HasSuffix bool          `json:"has_letter_suffix"`
}

// TakeIdentity is layer 2: a take inside a scene, in the slate's
// numbering, linked to the sound department's take labels by code.
type TakeIdentity struct {
	Scene      string   `json:"scene"`
	Take       int      `json:"take"`
	Kind       string   `json:"kind"` // regular | pickup
	SlateIDs   []string `json:"slate_ids"`
	SoundFiles []string `json:"sound_files"`
}

// ShotIdentity is layer 3: one camera shot, possibly covered by
// several clips (A/B cameras) and linked back to scene/take via tags.
type ShotIdentity struct {
	Shot        string   `json:"shot"`
	Camera      string   `json:"camera"`
	Clips       []string `json:"clips"`
	LinkedScene string   `json:"linked_scene,omitempty"`
	LinkedTake  int      `json:"linked_take,omitempty"`
	HasTag      bool     `json:"has_scene_take_tag"`
}

type Identities struct {
	Scenes []*SceneIdentity `json:"scenes"`
	Takes  []*TakeIdentity  `json:"takes"`
	Shots  []*ShotIdentity  `json:"shots"`
}

type Summary struct {
	SlateRows       int `json:"slate_rows"`
	SoundRecords    int `json:"sound_records"`
	CameraClips     int `json:"camera_clips"`
	HighConfidence  int `json:"high_confidence"`
	Review          int `json:"review"`
	DuplicateGroups int `json:"duplicate_groups"`
	Pickups         int `json:"pickups"`
	MissingSound    int `json:"missing_sound"`
	UnmatchedSound  int `json:"unmatched_sound"`
	UnmatchedCamera int `json:"unmatched_camera"`
}

type Report struct {
	GeneratedAt     time.Time        `json:"generated_at"`
	TimeToleranceS  int              `json:"time_tolerance_seconds"`
	Summary         Summary          `json:"summary"`
	Identities      Identities       `json:"identities"`
	Alignments      []*Alignment     `json:"alignments"`
	DuplicateTakes  []DuplicateGroup `json:"duplicate_takes"`
	Pickups         []PickupEntry    `json:"pickups"`
	MissingSound    []*Alignment     `json:"missing_sound"`
	UnmatchedSound  []*SoundRecord   `json:"unmatched_sound"`
	UnmatchedCamera []*CameraClip    `json:"unmatched_camera"`
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
