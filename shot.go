package cdlscope

import "fmt"

// Shot describes one editorial clip. SourceID is required for CDL matching.
// ReferenceFrame is the frame used by color to judge the grade, while Frames
// describes the clip's covered frame range(s). Either can be used to match a
// frame-scoped CDL.
type Shot struct {
	ID             string       `json:"id"`
	Scene          string       `json:"scene,omitempty"`
	ShotCode       string       `json:"shot,omitempty"`
	SourceID       string       `json:"sourceId,omitempty"`
	CameraID       string       `json:"cameraId,omitempty"`
	Reel           string       `json:"reel,omitempty"`
	ReferenceFrame *int64       `json:"referenceFrame,omitempty"`
	Frames         []FrameRange `json:"frames,omitempty"`
}

func (s Shot) validate() error {
	if s.ID == "" {
		return fmt.Errorf("%w: ID is empty", ErrInvalidShot)
	}
	for i, frames := range s.Frames {
		if err := frames.Validate(); err != nil {
			return fmt.Errorf("%w: frames[%d]: %v", ErrInvalidShot, i, err)
		}
	}
	return nil
}
