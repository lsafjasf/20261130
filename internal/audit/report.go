package audit

import "path/filepath"

// Report is the top-level shutter audit document.
type Report struct {
	Version     int           `json:"version"`
	Shot        Shot          `json:"shot"`
	Timing      TimingReport  `json:"timing"`
	Summary     Summary       `json:"summary"`
	Frames      []FrameReport `json:"frames"`
	Diagnostics Diagnostics   `json:"diagnostics"`
}

type Shot struct {
	ID     string `json:"id"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type TimingReport struct {
	PlateFPS            float64 `json:"plate_fps"`
	PlateShutterDeg     float64 `json:"plate_shutter_deg"`
	PlateExposureSec    float64 `json:"plate_exposure_seconds"`
	CGFPS               float64 `json:"cg_fps"`
	ConformFPS          float64 `json:"conform_fps"`
	ConformShutterDeg   float64 `json:"conform_shutter_deg"`
	ConformExposureSec  float64 `json:"conform_exposure_seconds"`
	TargetFPS           float64 `json:"target_fps"`
	TargetShutterDeg    float64 `json:"target_shutter_deg"`
	TargetExposureSec   float64 `json:"target_exposure_seconds"`
	RequiredCompShutter float64 `json:"required_comp_shutter_deg"`
	OvershutterFactor   float64 `json:"overshutter_factor"`
	PhysicalMismatch    bool    `json:"physical_mismatch"`
	FrameRateNote       string  `json:"frame_rate_compensation"`
}

type Summary struct {
	FramesAnalyzed         int              `json:"frames_analyzed"`
	Comparisons            []Comparison     `json:"comparisons"`
	OvershutterDetected    bool             `json:"overshutter_detected"`
	UnrecoverableOcclusion OcclusionSummary `json:"unrecoverable_occlusion"`
	Verdict                string           `json:"verdict"`
	Actions                []string         `json:"actions"`
}

// Comparison is a pair-level aggregate. Image-derived fields are only populated
// when the source image sequences are available; otherwise Availability=false.
type Comparison struct {
	A                   string  `json:"a"`
	B                   string  `json:"b"`
	Frames              int     `json:"frames"`
	MeanMAE             float64 `json:"mean_mae,omitempty"`
	MaxMAE              float64 `json:"max_mae,omitempty"`
	MeanBlurRatio       float64 `json:"mean_blur_ratio_a_to_b,omitempty"`
	MeanChangedFraction float64 `json:"mean_changed_fraction,omitempty"`
	BBlurrierFrames     int     `json:"b_blurrier_frames,omitempty"`
	ABlurrierFrames     int     `json:"a_blurrier_frames,omitempty"`
	Availability        string  `json:"availability"`
	Flag                bool    `json:"flag"`
}

type OcclusionSummary struct {
	FramesAffected   int      `json:"frames_affected"`
	TotalFrames      int      `json:"total_frames"`
	TotalPixelFrames int      `json:"total_pixel_frames"`
	MaxPixels        int      `json:"max_pixels"`
	MaxFraction      float64  `json:"max_fraction"`
	Labels           []string `json:"labels"`
}

type FrameReport struct {
	Frame          int        `json:"frame"`
	Kernel         KernelJSON `json:"kernel"`
	Reconstruction ReconJSON  `json:"reconstruction"`
	Occlusion      Occlusion  `json:"occlusion"`
}

type KernelJSON struct {
	Frame            int      `json:"frame"`
	Target           Window   `json:"target"`
	DurationSeconds  float64  `json:"target_duration_seconds"`
	ShutterDeg       float64  `json:"target_shutter_deg"`
	TargetFPS        float64  `json:"target_fps"`
	SourceFPS        float64  `json:"source_fps"`
	SourceMode       string   `json:"source_mode"`
	Samples          []Sample `json:"samples"`
	CoverageFraction float64  `json:"coverage_fraction"`
}

type Window struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

type ReconJSON struct {
	SourceFrames     []int     `json:"source_frames"`
	Weights          []float64 `json:"weights"`
	CoverageFraction float64   `json:"coverage_fraction"`
}

type Diagnostics struct {
	ComparisonMode string `json:"comparison_mode"`
	KernelCount    int    `json:"kernel_count"`
}

const frameRateNote = "在 24 fps 下匹配 0.015625s 需要 135°；帧率变化时不能直接沿用 270°。"

// BuildReport assembles the full report from timing config and decoded masks.
// maskDir holds occlusion.<frame>.png images relative to the repository root.
func BuildReport(cfg TimingConfig, shot Shot, maskDir, maskRelPattern string) (*Report, error) {
	ts := cfg.Summarize()
	kernels := cfg.BuildKernels(ts.PlateExposureSec, ts.RequiredShutterDeg)

	frames := make([]FrameReport, 0, len(kernels))
	occSummary := OcclusionSummary{TotalFrames: len(kernels)}
	labelSet := map[string]bool{}
	var labelOrder []string

	for _, k := range kernels {
		relPath := filepath.ToSlash(filepath.Join(maskRelPattern, maskFileName(k.Frame)))
		absPath := filepath.Join(maskDir, maskFileName(k.Frame))
		occ, err := AnalyzeOcclusion(k.Frame, absPath, 0.02)
		if err != nil {
			return nil, err
		}
		occ.MaskPath = relPath

		srcFrames := make([]int, len(k.Samples))
		weights := make([]float64, len(k.Samples))
		for i, s := range k.Samples {
			srcFrames[i] = s.Frame
			weights[i] = s.Weight
		}

		frames = append(frames, FrameReport{
			Frame: k.Frame,
			Kernel: KernelJSON{
				Frame:            k.Frame,
				Target:           Window{Start: k.Start, End: k.End},
				DurationSeconds:  k.DurationSeconds,
				ShutterDeg:       k.ShutterDeg,
				TargetFPS:        cfg.TargetFPS,
				SourceFPS:        cfg.CGFPS,
				SourceMode:       "point",
				Samples:          k.Samples,
				CoverageFraction: k.CoverageFraction,
			},
			Reconstruction: ReconJSON{
				SourceFrames:     srcFrames,
				Weights:          weights,
				CoverageFraction: k.CoverageFraction,
			},
			Occlusion: *occ,
		})

		if occ.Pixels > 0 {
			occSummary.FramesAffected++
			occSummary.TotalPixelFrames += occ.Pixels
			if occ.Pixels > occSummary.MaxPixels {
				occSummary.MaxPixels = occ.Pixels
			}
			if occ.Fraction > occSummary.MaxFraction {
				occSummary.MaxFraction = occ.Fraction
			}
			for _, r := range occ.Regions {
				if !labelSet[r.Label] {
					labelSet[r.Label] = true
					labelOrder = append(labelOrder, r.Label)
				}
			}
		}
	}

	occSummary.Labels = labelOrder

	return &Report{
		Version: 1,
		Shot:    shot,
		Timing: TimingReport{
			PlateFPS:            cfg.PlateFPS,
			PlateShutterDeg:     cfg.PlateShutterDeg,
			PlateExposureSec:    ts.PlateExposureSec,
			CGFPS:               cfg.CGFPS,
			ConformFPS:          cfg.ConformFPS,
			ConformShutterDeg:   cfg.ConformShutter,
			ConformExposureSec:  ts.ConformExposureSec,
			TargetFPS:           cfg.TargetFPS,
			TargetShutterDeg:    ts.RequiredShutterDeg,
			TargetExposureSec:   ts.TargetExposureSec,
			RequiredCompShutter: ts.RequiredShutterDeg,
			OvershutterFactor:   ts.OvershutterFactor,
			PhysicalMismatch:    ts.PhysicalMismatch,
			FrameRateNote:       frameRateNote,
		},
		Summary: Summary{
			FramesAnalyzed:         len(frames),
			Comparisons:            unavailableComparisons(len(frames)),
			OvershutterDetected:    ts.PhysicalMismatch,
			UnrecoverableOcclusion: occSummary,
			Verdict:                "回套快门与平板物理曝光不一致",
			Actions: []string{
				"将 24 fps 的合成快门设为 135°",
				"用锐利 CG 多相位样本重渲，不要对已交付回套做去模糊",
				"对报告的遮挡区域补 clean plate、擦除或从其他角度重建；这些像素的时间支撑不完整",
			},
		},
		Frames: frames,
		Diagnostics: Diagnostics{
			ComparisonMode: "kernel+occlusion (source image sequences unavailable)",
			KernelCount:    len(frames),
		},
	}, nil
}

func unavailableComparisons(frames int) []Comparison {
	pairs := [][2]string{
		{"cg", "conform"}, {"cg", "reconstructed"}, {"conform", "reconstructed"},
		{"plate", "cg"}, {"plate", "conform"}, {"plate", "reconstructed"},
	}
	out := make([]Comparison, 0, len(pairs))
	for _, p := range pairs {
		out = append(out, Comparison{
			A: p[0], B: p[1], Frames: frames,
			Availability: "unavailable: plate/CG/conform image sequences not present in workspace",
			Flag:         false,
		})
	}
	return out
}
