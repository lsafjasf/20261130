package output

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"strconv"

	"shadetrack/internal/model"
)

// WriteTimelineCSV emits the drift timeline: AE/AWB drift in stops plus
// per-channel log gain and local confidence, one row per camera per time.
func WriteTimelineCSV(w io.Writer, res *model.SolveResult) error {
	cw := csv.NewWriter(w)
	header := []string{
		"time_s", "camera", "ae_drift_stops",
		"awb_red_vs_green_stops", "awb_blue_vs_green_stops",
		"gain_log_r", "gain_log_g", "gain_log_b", "confidence",
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	fnum := func(v float64) string { return strconv.FormatFloat(v, 'f', 6, 64) }
	for _, n := range res.Timeline {
		row := []string{
			fnum(n.Time), n.Camera, fnum(n.AEStops),
			fnum(n.AWBRedX), fnum(n.AWBBlueX),
			fnum(n.GainLogR), fnum(n.GainLogG), fnum(n.GainLogB),
			fnum(n.Confidence),
		}
		if err := cw.Write(row); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// WriteCorrectionsJSON emits the inverse-gain curve samples that downstream
// tools interpolate linearly in time (in linear-light multiply space).
func WriteCorrectionsJSON(w io.Writer, res *model.SolveResult) error {
	doc := struct {
		Interpolation string             `json:"interpolation"`
		WorkingSpace  string             `json:"workingSpace"`
		Cameras       []string           `json:"cameras"`
		Corrections   []model.Correction `json:"corrections"`
		Residuals     []model.Residual   `json:"residuals"`
		AnchorCount   map[string]int     `json:"anchorCount"`
		Connected     bool               `json:"connected"`
	}{
		Interpolation: "linear-in-time, applied in linear scene light",
		WorkingSpace:  "linear Rec.709/sRGB primaries",
		Cameras:       res.Cameras,
		Corrections:   res.Corrections,
		Residuals:     res.Residuals,
		AnchorCount:   res.AnchorCount,
		Connected:     res.Connected,
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("encode corrections: %w", err)
	}
	return nil
}
