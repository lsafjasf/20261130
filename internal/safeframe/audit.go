package safeframe

// Audit evaluates every clip in the manifest.
func Audit(manifest Manifest, baseDir string, cfg Config) (Report, error) {
	if err := cfg.validate(); err != nil {
		return Report{}, err
	}
	if err := validateManifest(manifest); err != nil {
		return Report{}, err
	}

	report := Report{
		FrameRate: manifest.FrameRate,
		Clips:     make([]ClipResult, 0, len(manifest.Clips)),
	}
	for _, clip := range manifest.Clips {
		report.Clips = append(report.Clips, auditClip(clip, baseDir, cfg))
	}
	for _, result := range report.Clips {
		report.Summary.Clips++
		switch result.Verdict {
		case VerdictBaked:
			report.Summary.Baked++
			report.Affected = append(report.Affected, result.ID)
		case VerdictReview:
			report.Summary.NeedsReview++
		default:
			report.Summary.Clean++
		}
	}
	return report, nil
}

type sideAnalysis struct {
	frames   []raster
	samples  []SampleEvidence
	masks    [][]bool
	decodeOK int
}

func analyzeSide(ref MediaRef, baseDir string, color ColorSpec, cfg Config) sideAnalysis {
	out := sideAnalysis{
		samples: make([]SampleEvidence, 0, len(ref.FrameSamples)),
		masks:   make([][]bool, 0, len(ref.FrameSamples)),
	}
	for _, framePath := range ref.FrameSamples {
		frame, err := loadRaster(resolve(baseDir, framePath))
		if err != nil {
			out.samples = append(out.samples, SampleEvidence{Frame: framePath, Error: err.Error()})
			out.masks = append(out.masks, nil)
			continue
		}
		mask := colorMask(frame, color)
		geometry := detectGeometry(mask, frame.width, frame.height, cfg)
		count := 0
		for _, on := range mask {
			if on {
				count++
			}
		}
		out.frames = append(out.frames, frame)
		out.masks = append(out.masks, mask)
		out.decodeOK++
		out.samples = append(out.samples, SampleEvidence{
			Frame:           framePath,
			Width:           frame.width,
			Height:          frame.height,
			ColorMatchCount: count,
			Geometry:        geometry,
		})
	}
	return out
}

func effectiveColor(clip Clip, cfg Config) ColorSpec {
	if clip.ExpectedColor != nil {
		color := *clip.ExpectedColor
		if color.Tolerance == 0 {
			color.Tolerance = cfg.ColorTolerance
		}
		return color
	}
	return ColorSpec{
		Name:      "monitor default white",
		RGB:       RGB{R: 255, G: 255, B: 255},
		Tolerance: cfg.ColorTolerance,
	}
}

func auditClip(clip Clip, baseDir string, cfg Config) ClipResult {
	result := ClipResult{ID: clip.ID, Components: []ComponentEvidence{}}
	color := effectiveColor(clip, cfg)

	proxy := analyzeSide(clip.Proxy, baseDir, color, cfg)
	var original *sideAnalysis
	if clip.Original != nil && len(clip.Original.FrameSamples) > 0 {
		analyzed := analyzeSide(*clip.Original, baseDir, color, cfg)
		original = &analyzed
	}

	temporal := buildTemporal(proxy, cfg)
	for _, component := range []Component{ComponentSafetyFrame, ComponentCenterMark} {
		result.Components = append(result.Components,
			auditComponent(component, proxy, original, temporal, clip, cfg))
	}
	result.Metadata = compareMetadata(baseDir, clip)
	result.Verdict, result.Reasons = decideVerdict(
		proxy, original, result.Components, result.Metadata, cfg)
	return result
}
