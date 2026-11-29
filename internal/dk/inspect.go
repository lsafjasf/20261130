package dk

// inspectReport reports source-domain defects without repairing them.
func inspectReport(r *Report) {
	r.eachField(func(_ *Frame, f *Field) {
		measuredEdge := f.EdgeFlicker

		f.HasFillFG = f.HasFillFG || !f.FillFGBBox.Empty()
		f.HasKey = f.HasKey || !f.KeyBBox.Empty()
		f.TimingOffset = f.KeyPTS - f.FillPTS
		f.HalfFrame = f.HalfFrame || (r.Interlaced && abs(f.TimingOffset) == 1)
		f.CropAligned = f.CropAligned || (f.CropShift == Point{})

		f.BBoxMismatch = bboxMismatch(
			f.FillFGBBox, f.HasFillFG, f.KeyBBox, f.HasKey,
		)
		f.Coherent = f.HasFillFG == f.HasKey
		if f.HasFillFG && f.HasKey {
			f.Coherent = f.BBoxMismatch == (Point{})
		}
		if f.MissingKey {
			f.Coherent = false
		}

		if !(f.HasFillFG && f.HasKey) {
			f.AlphaCoverage = 0
			f.EdgePixels = 0
		}

		f.EarlyRelease = f.HasFillFG && !f.HasKey
		f.EdgeFlicker = measuredEdge
		f.Held = false
		f.Flags = nil

		if f.HalfFrame {
			addFlag(f, FlagHalfFrame)
		}
		if f.MissingKey {
			addFlag(f, FlagMissingKey)
		}
		if f.EarlyRelease {
			addFlag(f, FlagEarlyRelease)
		}
		if f.EdgeFlicker {
			addFlag(f, FlagEdgeFlicker)
		}
		if !f.Coherent {
			addFlag(f, FlagAlphaRGB)
		}
		if !f.CropAligned {
			addFlag(f, FlagCropDrift)
		}
	})
}
