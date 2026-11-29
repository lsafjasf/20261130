package clipmerge

import (
	"encoding/json"
	"fmt"
	"io"
)

// Manifest describes clips in recording order. Timecodes are SMPTE-style
// HH:MM:SS:FF (non-drop) or HH:MM:SS;FF (drop-frame).
type Manifest struct {
	FrameRate string `json:"frame_rate"`
	Clips     []Clip `json:"clips"`
}

// Clip is one source clip or a card-spanning fragment.
type Clip struct {
	ID             string `json:"clip"`
	Sequence       int64  `json:"sequence"`
	Path           string `json:"path"`
	Size           int64  `json:"size"`
	StartTimecode  string `json:"start_timecode"`
	DurationFrames int64  `json:"duration_frames"`
	ValidFrames    int64  `json:"valid_frames,omitempty"`
	GoodBytes      int64  `json:"good_bytes,omitempty"`
	EndState       string `json:"end_state,omitempty"`
	Head           *Probe `json:"head,omitempty"`
	Tail           *Probe `json:"tail,omitempty"`
}

// Probe identifies a contiguous encoded-stream byte range and its SHA-256.
// Frames is the number of frames covered by that range.
type Probe struct {
	Timecode string `json:"timecode"`
	Offset   int64  `json:"offset"`
	Bytes    int64  `json:"bytes"`
	Frames   int64  `json:"frames"`
	SHA256   string `json:"sha256"`
}

// Report is the reconstruction plan. NewClips are in playback order.
type Report struct {
	Asset      Asset        `json:"asset"`
	NewClips   []OutputClip `json:"new_clips"`
	Boundaries []Boundary   `json:"boundaries"`
}

type Asset struct {
	StartTimecode        string      `json:"start_timecode"`
	EndTimecodeExclusive string      `json:"end_timecode_exclusive"`
	TimelineStartFrame   int64       `json:"timeline_start_frame"`
	TimelineEndFrame     int64       `json:"timeline_end_frame_exclusive"`
	SpanFrames           int64       `json:"span_frames"`
	Frames               int64       `json:"frames"`
	Bytes                int64       `json:"bytes"`
	Contiguous           bool        `json:"contiguous"`
	Ranges               []ByteRange `json:"byte_ranges"`
}

type OutputClip struct {
	Name                 string      `json:"name"`
	SourceClip           string      `json:"source_clip"`
	StartTimecode        string      `json:"start_timecode"`
	EndTimecodeExclusive string      `json:"end_timecode_exclusive"`
	TimelineStartFrame   int64       `json:"timeline_start_frame"`
	TimelineEndFrame     int64       `json:"timeline_end_frame_exclusive"`
	Frames               int64       `json:"frames"`
	TrimmedHeadBytes     int64       `json:"trimmed_head_bytes"`
	TrimmedTailBytes     int64       `json:"trimmed_tail_bytes"`
	Ranges               []ByteRange `json:"byte_ranges"`
}

// ByteRange is relative to the source clip file. Offsets are zero-based and
// the end is offset+bytes.
type ByteRange struct {
	Source       string `json:"source"`
	Offset       int64  `json:"offset"`
	EndExclusive int64  `json:"end_exclusive"`
	Bytes        int64  `json:"bytes"`
}

type Boundary struct {
	PreviousClip        string `json:"previous_clip"`
	NextClip            string `json:"next_clip"`
	Kind                string `json:"kind"`
	PreviousEndTimecode string `json:"previous_end_timecode_exclusive"`
	NextStartTimecode   string `json:"next_start_timecode"`
	OverlapFrames       int64  `json:"overlap_frames"`
	GapFrames           int64  `json:"gap_frames"`
	TrimmedFrames       int64  `json:"trimmed_frames"`
	TrimmedBytes        int64  `json:"trimmed_bytes"`
	VerifiedSHA256      bool   `json:"verified_sha256"`
	PowerLoss           bool   `json:"power_loss"`
	ExcludedTailBytes   int64  `json:"excluded_tail_bytes"`
	MissingFrames       int64  `json:"missing_frames"`
	Note                string `json:"note,omitempty"`
}

const (
	KindTrueOverlap          = "true_overlap"
	KindCameraDuplicateFrame = "camera_duplicate_frame"
	KindPowerLossTruncation  = "power_loss_truncation"
	KindCleanJoin            = "clean_join"
	KindGap                  = "gap"
)

// LoadManifest decodes one JSON manifest and rejects unknown fields.
func LoadManifest(r io.Reader) (*Manifest, error) {
	dec := json.NewDecoder(r)
	dec.DisallowUnknownFields()
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("decode manifest: multiple JSON values")
		}
		return nil, fmt.Errorf("decode manifest: %w", err)
	}
	return &m, nil
}
