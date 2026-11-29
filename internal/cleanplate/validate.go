package cleanplate

import (
	"fmt"
	"strings"
)

func validateConfig(cfg Config) error {
	if cfg.MaxMAE < 0 || cfg.MaxMAE > 1 {
		return fmt.Errorf("max MAE must be between 0 and 1")
	}
	if cfg.MaxChangedFraction < 0 || cfg.MaxChangedFraction > 1 {
		return fmt.Errorf("max changed fraction must be between 0 and 1")
	}
	return nil
}

func validateManifest(manifest Manifest) error {
	seenShots := make(map[string]struct{}, len(manifest.Shots))
	for i, shot := range manifest.Shots {
		if strings.TrimSpace(shot.ID) == "" {
			return fmt.Errorf("shot %d: id is required", i)
		}
		if _, exists := seenShots[shot.ID]; exists {
			return fmt.Errorf("duplicate shot id %q", shot.ID)
		}
		seenShots[shot.ID] = struct{}{}

		if shot.HeadFrame != nil && *shot.HeadFrame < 0 {
			return fmt.Errorf("shot %s: head_frame must be non-negative", shot.ID)
		}
		if shot.TailFrame != nil && *shot.TailFrame < 0 {
			return fmt.Errorf("shot %s: tail_frame must be non-negative", shot.ID)
		}
		for j, region := range shot.OverlayRegions {
			if region.Width <= 0 || region.Height <= 0 || region.X < 0 || region.Y < 0 {
				return fmt.Errorf("shot %s: invalid overlay region %d", shot.ID, j)
			}
		}

		seenDeliveries := make(map[string]struct{}, len(shot.Deliveries))
		for j, delivery := range shot.Deliveries {
			if strings.TrimSpace(delivery.Name) == "" {
				return fmt.Errorf("shot %s: delivery %d needs a name", shot.ID, j)
			}
			if _, exists := seenDeliveries[delivery.Name]; exists {
				return fmt.Errorf("shot %s: duplicate delivery name %q", shot.ID, delivery.Name)
			}
			seenDeliveries[delivery.Name] = struct{}{}
			if delivery.HeadFrame != nil && *delivery.HeadFrame < 0 {
				return fmt.Errorf("shot %s delivery %s: head_frame must be non-negative", shot.ID, delivery.Name)
			}
			if delivery.TailFrame != nil && *delivery.TailFrame < 0 {
				return fmt.Errorf("shot %s delivery %s: tail_frame must be non-negative", shot.ID, delivery.Name)
			}
		}
	}
	return nil
}
