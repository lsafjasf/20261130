package dk

import "sort"

// Mode selects whether the source defect is reported or repaired.
type Mode int

const (
	// Raw reports fill/key defects without changing timing or key state.
	Raw Mode = iota
	// Aligned retimes the key to fill, holds key alpha across a short gap,
	// and reports the repaired per-field state.
	Aligned
)

// Options controls analysis thresholds.
type Options struct {
	Mode Mode
	// EdgeFlickerRatio is the relative edge-count jump treated as flicker.
	EdgeFlickerRatio float64
	// EdgeFlickerMinPixels avoids flagging sub-pixel measurement noise.
	EdgeFlickerMinPixels int
}

// DefaultOptions returns conservative edge-flicker thresholds.
func DefaultOptions(mode Mode) Options {
	return Options{
		Mode:                 mode,
		EdgeFlickerRatio:     0.20,
		EdgeFlickerMinPixels: 2,
	}
}

// Analyze is the default entry point and returns the aligned view.
func Analyze(in Report) Report {
	return AnalyzeWithOptions(in, DefaultOptions(Aligned))
}

// AnalyzeWithOptions recomputes every field flag and summary count.
func AnalyzeWithOptions(in Report, opt Options) Report {
	out := cloneReport(in)
	if !out.Interlaced {
		for _, frame := range out.Frames {
			if len(frame.Fields) == 2 {
				out.Interlaced = true
				break
			}
		}
	}
	out.HalfFrames = 0
	out.EarlyReleases = 0
	out.EdgeFlickers = 0
	out.Incoherent = 0
	out.CropDrift = 0
	out.HeldFields = 0
	out.MissingKeys = 0

	if opt.EdgeFlickerRatio <= 0 {
		opt.EdgeFlickerRatio = 0.20
	}
	if opt.EdgeFlickerMinPixels <= 0 {
		opt.EdgeFlickerMinPixels = 2
	}
	if opt.Mode == Raw {
		inspectReport(&out)
	} else {
		alignReport(&out)
	}
	detectEdgeFlicker(&out, opt)
	finalize(&out, opt.Mode)
	return out
}

func (r *Report) eachField(fn func(*Frame, *Field)) {
	for fi := range r.Frames {
		for ki := range r.Frames[fi].Fields {
			fn(&r.Frames[fi], &r.Frames[fi].Fields[ki])
		}
	}
}

func finalize(r *Report, mode Mode) {
	for fi := range r.Frames {
		f := &r.Frames[fi]
		seen := make(map[string]bool)
		f.Flags = make([]string, 0)
		for _, fld := range f.Fields {
			for _, flag := range fld.Flags {
				if !seen[flag] {
					seen[flag] = true
					f.Flags = append(f.Flags, flag)
				}
			}
		}
		sort.Strings(f.Flags)
		f.Verdict = verdict(f.Flags, mode)
	}

	r.eachField(func(_ *Frame, f *Field) {
		if f.HalfFrame {
			r.HalfFrames++
		}
		if f.EarlyRelease {
			r.EarlyReleases++
		}
		if f.EdgeFlicker {
			r.EdgeFlickers++
		}
		if !f.Coherent {
			r.Incoherent++
		}
		if f.Held {
			r.HeldFields++
		}
		if f.MissingKey {
			r.MissingKeys++
		}
		// Crop drift matters on keyed output; blank fields cannot expose it.
		if hasFlag(f.Flags, FlagCropDrift) && f.HasFillFG && f.HasKey {
			r.CropDrift++
		}
	})
}

func verdict(flags []string, mode Mode) string {
	has := func(name string) bool { return hasFlag(flags, name) }
	if mode == Raw {
		if has(FlagHalfFrame) || has(FlagMissingKey) || has(FlagEarlyRelease) ||
			has(FlagEdgeFlicker) || has(FlagAlphaRGB) {
			return "FAIL"
		}
	} else {
		if has(FlagHalfFrame) || has(FlagMissingKey) || has(FlagEarlyRelease) ||
			has(FlagEdgeFlicker) {
			return "FAIL"
		}
		if has(FlagAlphaRGB) || has(FlagKeyHeld) {
			return "RECOVERED"
		}
	}
	if len(flags) != 0 {
		return "WARN"
	}
	return "OK"
}

func hasFlag(flags []string, want string) bool {
	for _, flag := range flags {
		if flag == want {
			return true
		}
	}
	return false
}

func addFlag(f *Field, flag string) {
	if !hasFlag(f.Flags, flag) {
		f.Flags = append(f.Flags, flag)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func bboxMismatch(fill Box, hasFill bool, key Box, hasKey bool) Point {
	switch {
	case hasFill && hasKey:
		return Point{
			X: abs(fill.Min.X-key.Min.X) + abs(fill.Max.X-key.Max.X),
			Y: abs(fill.Min.Y-key.Min.Y) + abs(fill.Max.Y-key.Max.Y),
		}
	case hasFill:
		return Point{X: fill.Max.X - fill.Min.X, Y: fill.Max.Y - fill.Min.Y}
	case hasKey:
		return Point{X: key.Max.X - key.Min.X, Y: key.Max.Y - key.Min.Y}
	default:
		return Point{}
	}
}

func cloneReport(in Report) Report {
	out := in
	out.Frames = make([]Frame, len(in.Frames))
	for i, frame := range in.Frames {
		out.Frames[i] = frame
		out.Frames[i].Flags = append([]string(nil), frame.Flags...)
		out.Frames[i].Fields = make([]Field, len(frame.Fields))
		copy(out.Frames[i].Fields, frame.Fields)
		for j := range out.Frames[i].Fields {
			out.Frames[i].Fields[j].Flags = append([]string(nil), frame.Fields[j].Flags...)
		}
	}
	return out
}
