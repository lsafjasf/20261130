package report

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"sort"
	"strconv"

	"horizoncal/internal/calibrate"
	"horizoncal/internal/model"
)

type Report struct {
	SchemaVersion   int                   `json:"schema_version"`
	Input           InputInfo             `json:"input"`
	ClockMapping    ClockMappingInfo      `json:"clock_mapping"`
	Frames          FrameInfo             `json:"frames"`
	IMU             IMUInfo               `json:"imu"`
	PreCalibration  calibrate.ErrorStats  `json:"pre_calibration_error_deg"`
	PostCalibration calibrate.ErrorStats  `json:"post_calibration_error_deg"`
	HorizonDrift    calibrate.MotionStats `json:"horizon_drift_deg"`
	RealMotion      calibrate.MotionStats `json:"real_motion_deg"`
	Comparison      Comparison            `json:"comparison"`
	Calibration     CalibrationInfo       `json:"calibration"`
}

type InputInfo struct {
	IMUPath         string  `json:"imu_path"`
	FramesPath      string  `json:"frames_path"`
	ExposureDelayMS float64 `json:"exposure_delay_ms"`
}

type ClockMappingInfo struct {
	Formula           string  `json:"formula"`
	VideoAnchorNS     int64   `json:"video_anchor_ns"`
	IMUAtAnchorNS     int64   `json:"imu_at_video_anchor_ns"`
	Scale             float64 `json:"scale"`
	Correlation       float64 `json:"motion_correlation"`
	FitPoints         int     `json:"fit_points"`
	Mode              string  `json:"mode"`
	CoverageFraction  float64 `json:"coverage_fraction"`
	FirstScanoutIMUNS int64   `json:"first_scanout_imu_ns"`
	LastScanoutIMUNS  int64   `json:"last_scanout_imu_ns"`
}

type FrameInfo struct {
	Count           int          `json:"count"`
	Valid           int          `json:"valid"`
	Invalid         int          `json:"invalid"`
	NominalPeriodMS float64      `json:"nominal_period_ms"`
	DroppedFrames   int          `json:"dropped_frames"`
	DropoutEvents   int          `json:"dropout_events"`
	DropoutGaps     []DropoutGap `json:"dropout_gaps"`
}

type DropoutGap struct {
	AtFrameIndex  int   `json:"at_frame_index"`
	AtPTSNS       int64 `json:"at_pts_ns"`
	DroppedBefore int   `json:"dropped_before"`
}

type IMUInfo struct {
	Count          int     `json:"count"`
	MedianPeriodMS float64 `json:"median_period_ms"`
	DurationS      float64 `json:"duration_s"`
	GapCount       int     `json:"gap_count"`
	MaxGapMS       float64 `json:"max_gap_ms"`
}

type Comparison struct {
	DominantMotion        string  `json:"dominant_motion"`
	DriftToMotionRMSRatio float64 `json:"drift_to_motion_rms_ratio"`
	RMSEImprovementPct    float64 `json:"rmse_improvement_pct"`
	Interpretation        string  `json:"interpretation"`
}

type CalibrationInfo struct {
	Method        string  `json:"method"`
	DriftWindowMS float64 `json:"drift_window_ms"`
	Formula       string  `json:"formula"`
}

func Build(imu []model.IMUSample, frames []model.Frame, mapping model.Mapping,
	mapped []model.MappedFrame, result calibrate.Result, input InputInfo,
	driftWindowNS int64) Report {

	period := medianInt(diffInts(framePTS(frames)))
	dropped, events := 0, 0
	gaps := make([]DropoutGap, 0)
	for _, f := range frames {
		if f.GapBefore {
			dropped += f.DroppedBefore
			events++
			gaps = append(gaps, DropoutGap{
				AtFrameIndex: f.Index, AtPTSNS: f.PTSNS, DroppedBefore: f.DroppedBefore,
			})
		}
	}
	valid := 0
	for _, m := range mapped {
		if m.Valid {
			valid++
		}
	}
	imuPeriod := medianInt(diffInts(imuTimes(imu)))
	gapCount, maxIMUGap := imuGaps(imu, imuPeriod)
	ratio := 0.0
	if result.RealMotion.RMSDeg > 1e-12 {
		ratio = result.HorizonDrift.RMSDeg / result.RealMotion.RMSDeg
	}
	interpretation := "horizon drift dominates the low-frequency residual"
	if result.DominantMotion == "real_motion" {
		interpretation = "real roll motion dominates; only slow residual is calibrated"
	}

	coverage := 0.0
	if len(mapped) > 0 {
		coverage = float64(valid) / float64(len(mapped))
	}
	r := Report{
		SchemaVersion: 1,
		Input:         input,
		ClockMapping: ClockMappingInfo{
			Formula:           "imu_ns = imu_at_video_anchor_ns + scale * (video_ns - video_anchor_ns)",
			VideoAnchorNS:     mapping.VideoAnchorNS,
			IMUAtAnchorNS:     mapping.IMUAtAnchorNS,
			Scale:             mapping.Scale,
			Correlation:       mapping.Correlation,
			FitPoints:         mapping.FitPoints,
			Mode:              mapping.Mode,
			CoverageFraction:  coverage,
			FirstScanoutIMUNS: mappedScanout(mapped, true),
			LastScanoutIMUNS:  mappedScanout(mapped, false),
		},
		Frames: FrameInfo{
			Count: len(frames), Valid: valid, Invalid: len(frames) - valid,
			NominalPeriodMS: float64(period) / 1e6, DroppedFrames: dropped,
			DropoutEvents: events, DropoutGaps: gaps,
		},
		IMU: IMUInfo{
			Count: len(imu), MedianPeriodMS: float64(imuPeriod) / 1e6,
			DurationS: float64(imu[len(imu)-1].TimeNS-imu[0].TimeNS) / 1e9,
			GapCount:  gapCount, MaxGapMS: float64(maxIMUGap) / 1e6,
		},
		PreCalibration:  result.PreError,
		PostCalibration: result.PostError,
		HorizonDrift:    result.HorizonDrift,
		RealMotion:      result.RealMotion,
		Comparison: Comparison{
			DominantMotion:        result.DominantMotion,
			DriftToMotionRMSRatio: ratio,
			RMSEImprovementPct:    result.ImprovementPct,
			Interpretation:        interpretation,
		},
		Calibration: CalibrationInfo{
			Method:        "robust low-frequency residual (median + local-linear)",
			DriftWindowMS: float64(driftWindowNS) / 1e6,
			Formula:       "corrected_roll = imu_roll - horizon_drift",
		},
	}
	return r
}

func WriteJSON(w io.Writer, r Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

func WriteFrames(w io.Writer, rows []model.Row) error {
	cw := csv.NewWriter(w)
	defer cw.Flush()
	header := []string{"frame_index", "pts_ns", "scanout_ns", "scanout_imu_ns",
		"imu_roll_deg", "horizon_deg", "raw_error_deg", "horizon_drift_deg",
		"corrected_roll_deg", "calibrated_error_deg", "real_motion_deg",
		"gap_before", "dropped_before", "imu_gap_ns", "valid"}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, row := range rows {
		rec := []string{
			strconv.Itoa(row.Index), strconv.FormatInt(row.PTSNS, 10),
			strconv.FormatInt(row.ScanoutNS, 10), strconv.FormatInt(row.ScanoutIMUNS, 10),
			f6(row.IMURollDeg), f6(row.HorizonDeg), f6(row.RawErrorDeg),
			f6(row.DriftDeg), f6(row.CorrectedRollDeg), f6(row.CalibratedErrorDeg),
			f6(row.RealMotionDeg), strconv.FormatBool(row.GapBefore),
			strconv.Itoa(row.DroppedBefore), strconv.FormatInt(row.IMUGapNS, 10),
			strconv.FormatBool(row.Valid),
		}
		if !row.Valid {
			for _, i := range []int{4, 5, 6, 7, 8, 9, 10} {
				rec[i] = ""
			}
		}
		if err := cw.Write(rec); err != nil {
			return err
		}
	}
	return cw.Error()
}

func f6(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return ""
	}
	return strconv.FormatFloat(v, 'f', 6, 64)
}

func mappedScanout(m []model.MappedFrame, first bool) int64 {
	if first {
		for _, x := range m {
			if x.Valid {
				return x.ScanoutIMUNS
			}
		}
		return 0
	}
	for i := len(m) - 1; i >= 0; i-- {
		if m[i].Valid {
			return m[i].ScanoutIMUNS
		}
	}
	return 0
}

func framePTS(frames []model.Frame) []int64 {
	out := make([]int64, len(frames))
	for i := range frames {
		out[i] = frames[i].PTSNS
	}
	return out
}

func imuTimes(imu []model.IMUSample) []int64 {
	out := make([]int64, len(imu))
	for i := range imu {
		out[i] = imu[i].TimeNS
	}
	return out
}

func diffInts(v []int64) []int64 {
	out := make([]int64, 0, len(v)-1)
	for i := 1; i < len(v); i++ {
		if v[i] > v[i-1] {
			out = append(out, v[i]-v[i-1])
		}
	}
	return out
}

func medianInt(v []int64) int64 {
	if len(v) == 0 {
		return 0
	}
	sort.Slice(v, func(i, j int) bool { return v[i] < v[j] })
	return v[len(v)/2]
}

func imuGaps(imu []model.IMUSample, period int64) (int, int64) {
	if period <= 0 {
		return 0, 0
	}
	count, maxGap := 0, int64(0)
	for i := 1; i < len(imu); i++ {
		d := imu[i].TimeNS - imu[i-1].TimeNS
		if d > period*3/2 {
			count++
			if d > maxGap {
				maxGap = d
			}
		}
	}
	return count, maxGap
}

func Validate(r Report) error {
	if r.Frames.Valid < 3 {
		return fmt.Errorf("too few valid mapped frames: %d", r.Frames.Valid)
	}
	return nil
}
