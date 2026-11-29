package cleanplate

import (
	"encoding/json"
	"fmt"
	"io"
)

// WriteText writes a compact human-readable report.
func WriteText(w io.Writer, report Report) error {
	if _, err := fmt.Fprintf(w, "TEXTLESS 底板审计  镜头 %d  可回套 %d  必须重出 %d\n",
		report.Summary.Shots, report.Summary.Ready, report.Summary.MustRemake); err != nil {
		return err
	}
	if len(report.RemakeIDs) == 0 {
		_, err := fmt.Fprintln(w, "必须重出底板: 无")
		return err
	}
	if _, err := fmt.Fprintln(w, "必须重出底板:"); err != nil {
		return err
	}
	for _, shot := range report.Shots {
		if shot.Status != StatusRemake {
			continue
		}
		if _, err := fmt.Fprintf(w, "  %s: %s\n", shot.ID, formatReasons(shot.Reasons)); err != nil {
			return err
		}
		for _, rejected := range shot.Rejected {
			if _, err := fmt.Fprintf(w, "    - %s: %s\n", rejected.Delivery, formatReasons(rejected.Reasons)); err != nil {
				return err
			}
			for _, check := range rejected.Checks {
				if check.Error != "" {
					if _, err := fmt.Fprintf(w, "      %s: %s\n", check.Position, check.Error); err != nil {
						return err
					}
					continue
				}
				if _, err := fmt.Fprintf(w,
					"      %s: MAE=%.4f changed=%.2f%% mismatch=%t\n",
					check.Position, check.MAE, check.ChangedFraction*100, check.Mismatch,
				); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// WriteJSON writes the complete machine-readable report.
func WriteJSON(w io.Writer, report Report) error {
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	return encoder.Encode(report)
}
