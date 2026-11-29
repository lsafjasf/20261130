package safeframe

import (
	"fmt"
	"strings"
)

// Config controls the three evidence channels.
type Config struct {
	// ColorTolerance is the default per-channel tolerance when a clip does not
	// declare expected_overlay_color.
	ColorTolerance int
	// StabilityTolerance is the max per-channel spread across samples for a
	// pixel to count as temporally stable.
	StabilityTolerance int
	// MinStableFraction of candidate pixels must be stable across samples.
	MinStableFraction float64
	// MinPersistentFraction of decoded samples must contain the component.
	MinPersistentFraction float64
	// MinMotionFraction of pixels changing between two consecutive samples is
	// enough to declare the photographed content in motion.
	MinMotionFraction float64
	// PixelChangeThreshold is the per-channel delta counted as picture motion.
	PixelChangeThreshold uint8
	// MinLinePixels is the run length needed to recognize a straight line.
	MinLinePixels int
	// InsetToleranceRel is the symmetric-inset tolerance as a frame fraction.
	InsetToleranceRel float64
	// MinOverlapFraction below which original pixels explain proxy candidates.
	MinOverlapFraction float64
	// MinSamples is the smallest usable sample count per side.
	MinSamples int
}

// DefaultConfig is deliberately conservative: it errs toward needs_review
// rather than calling a baked overlay on weak evidence.
func DefaultConfig() Config {
	return Config{
		ColorTolerance:        26,
		StabilityTolerance:    10,
		MinStableFraction:     0.85,
		MinPersistentFraction: 0.80,
		MinMotionFraction:     0.05,
		PixelChangeThreshold:  18,
		MinLinePixels:         12,
		InsetToleranceRel:     0.02,
		MinOverlapFraction:    0.25,
		MinSamples:            3,
	}
}

func (c Config) validate() error {
	if c.ColorTolerance < 0 || c.ColorTolerance > 255 {
		return fmt.Errorf("color tolerance must be between 0 and 255")
	}
	if c.StabilityTolerance < 0 || c.StabilityTolerance > 255 {
		return fmt.Errorf("stability tolerance must be between 0 and 255")
	}
	for name, value := range map[string]float64{
		"min stable fraction":     c.MinStableFraction,
		"min persistent fraction": c.MinPersistentFraction,
		"min motion fraction":     c.MinMotionFraction,
		"inset tolerance":         c.InsetToleranceRel,
		"min overlap fraction":    c.MinOverlapFraction,
	} {
		if value < 0 || value > 1 {
			return fmt.Errorf("%s must be between 0 and 1", name)
		}
	}
	if c.MinLinePixels < 2 {
		return fmt.Errorf("min line pixels must be at least 2")
	}
	if c.MinSamples < 2 {
		return fmt.Errorf("min samples must be at least 2")
	}
	return nil
}

func validateManifest(m Manifest) error {
	if len(m.Clips) == 0 {
		return fmt.Errorf("manifest contains no clips")
	}
	seen := make(map[string]struct{}, len(m.Clips))
	for i, clip := range m.Clips {
		if strings.TrimSpace(clip.ID) == "" {
			return fmt.Errorf("clip %d: id is required", i)
		}
		if _, dup := seen[clip.ID]; dup {
			return fmt.Errorf("duplicate clip id %q", clip.ID)
		}
		seen[clip.ID] = struct{}{}
		if len(clip.Proxy.FrameSamples) == 0 {
			return fmt.Errorf("clip %s: proxy frame_samples are required", clip.ID)
		}
		for j, path := range clip.Proxy.FrameSamples {
			if strings.TrimSpace(path) == "" {
				return fmt.Errorf("clip %s: proxy sample %d has empty path", clip.ID, j)
			}
		}
		if clip.Original != nil {
			for j, path := range clip.Original.FrameSamples {
				if strings.TrimSpace(path) == "" {
					return fmt.Errorf("clip %s: original sample %d has empty path", clip.ID, j)
				}
			}
		}
		if clip.ExpectedColor != nil && clip.ExpectedColor.Tolerance < 0 {
			return fmt.Errorf("clip %s: overlay color tolerance must be non-negative", clip.ID)
		}
	}
	return nil
}
