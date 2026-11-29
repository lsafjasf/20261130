package cdlscope

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
)

// RGB is a three-component color value.
type RGB [3]float64

// FrameRange is an inclusive frame range. A single-frame reference is
// represented as Start == End.
type FrameRange struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func (r FrameRange) Validate() error {
	if r.Start < 0 || r.End < r.Start {
		return fmt.Errorf("invalid frame range %d..%d", r.Start, r.End)
	}
	return nil
}

func (r FrameRange) contains(frame int64) bool {
	return frame >= r.Start && frame <= r.End
}

func (r FrameRange) overlaps(other FrameRange) bool {
	return r.Start <= other.End && other.Start <= r.End
}

// Scope limits where a CDL may be used. SourceID is mandatory: a missing
// source on either side is never treated as a wildcard. At least one of Scene,
// Shot or Frames must also be present so a scope cannot act as a global default.
type Scope struct {
	Scene    string       `json:"scene,omitempty"`
	Shot     string       `json:"shot,omitempty"`
	SourceID string       `json:"sourceId,omitempty"`
	CameraID string       `json:"cameraId,omitempty"`
	Reel     string       `json:"reel,omitempty"`
	Frames   []FrameRange `json:"frames,omitempty"`
}

func (s Scope) Validate() error {
	if s.SourceID == "" {
		return ErrScopeMissingSourceID
	}
	if s.Scene == "" && s.Shot == "" && len(s.Frames) == 0 {
		return ErrScopeNotSpecific
	}
	for i, frames := range s.Frames {
		if err := frames.Validate(); err != nil {
			return fmt.Errorf("scope frames[%d]: %w", i, err)
		}
	}
	return nil
}

// CDL is an ASC CDL plus one or more application scopes. Multiple scopes let
// one delivered grade cover several explicitly identified shots.
type CDL struct {
	ID         string  `json:"id"`
	Name       string  `json:"name,omitempty"`
	Slope      RGB     `json:"slope"`
	Offset     RGB     `json:"offset"`
	Power      RGB     `json:"power"`
	Saturation float64 `json:"saturation"`
	Scopes     []Scope `json:"scopes"`
}

// UnmarshalJSON gives omitted ASC CDL values their identity defaults while
// still allowing an explicitly supplied zero value.
func (c *CDL) UnmarshalJSON(data []byte) error {
	type cdlAlias CDL
	decoded := cdlAlias{
		Slope:      RGB{1, 1, 1},
		Power:      RGB{1, 1, 1},
		Saturation: 1,
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*c = CDL(decoded)
	return nil
}

// NewCDL returns an identity grade with the supplied identifier and scopes.
func NewCDL(id string, scopes ...Scope) CDL {
	return CDL{
		ID:         id,
		Slope:      RGB{1, 1, 1},
		Power:      RGB{1, 1, 1},
		Saturation: 1,
		Scopes:     scopes,
	}
}

// Validate checks both the CDL values and its application scopes.
func (c CDL) Validate() error {
	if c.ID == "" {
		return errors.New("CDL ID is empty")
	}
	if len(c.Scopes) == 0 {
		return fmt.Errorf("CDL %q has no scopes", c.ID)
	}
	for i, scope := range c.Scopes {
		if err := scope.Validate(); err != nil {
			return fmt.Errorf("CDL %q scopes[%d]: %w", c.ID, i, err)
		}
	}
	for channel, value := range c.Slope {
		if math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
			return fmt.Errorf("CDL %q slope[%d] must be finite and non-negative", c.ID, channel)
		}
	}
	for channel, value := range c.Offset {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return fmt.Errorf("CDL %q offset[%d] must be finite", c.ID, channel)
		}
	}
	for channel, value := range c.Power {
		if math.IsNaN(value) || math.IsInf(value, 0) || value <= 0 {
			return fmt.Errorf("CDL %q power[%d] must be finite and positive", c.ID, channel)
		}
	}
	if math.IsNaN(c.Saturation) || math.IsInf(c.Saturation, 0) || c.Saturation < 0 {
		return fmt.Errorf("CDL %q saturation must be finite and non-negative", c.ID)
	}
	return nil
}

// Apply applies this CDL to one linear code value using the ASC CDL formula.
// Input and output are clamped to [0, 1] in both directions.
func (c CDL) Apply(code RGB) (RGB, error) {
	if err := c.Validate(); err != nil {
		return RGB{}, err
	}

	var corrected RGB
	for channel := range corrected {
		value := code[channel]
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return RGB{}, fmt.Errorf("input channel %d is not finite", channel)
		}
		value = clamp01(value*c.Slope[channel] + c.Offset[channel])
		corrected[channel] = math.Pow(value, c.Power[channel])
	}
	luma := 0.2126*corrected[0] + 0.7152*corrected[1] + 0.0722*corrected[2]
	for channel := range corrected {
		corrected[channel] = clamp01(luma + c.Saturation*(corrected[channel]-luma))
	}
	return corrected, nil
}

func clamp01(value float64) float64 {
	return math.Max(0, math.Min(1, value))
}
