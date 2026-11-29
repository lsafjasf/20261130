package dk

type keySample struct {
	pts     int
	bbox    Box
	hasKey  bool
	alpha   float64
	edges   int
	frameNo int
	fieldNo int
}

// alignReport retimes key samples onto the fill timeline, repairs a short
// premature key release by holding the last valid alpha, and normalizes crop.
func alignReport(r *Report) {
	samples := make(map[int]keySample)
	r.eachField(func(_ *Frame, f *Field) {
		hasKey := f.HasKey || !f.KeyBBox.Empty()
		s := keySample{
			pts: f.KeyPTS, bbox: f.KeyBBox, hasKey: hasKey,
			alpha: f.AlphaCoverage, edges: f.EdgePixels,
			frameNo: f.FrameNo, fieldNo: f.FieldNo,
		}
		old, found := samples[s.pts]
		if !found || (!old.hasKey && s.hasKey) {
			samples[s.pts] = s
		}
	})

	var last *keySample
	r.eachField(func(_ *Frame, f *Field) {
		measuredEdge := f.EdgeFlicker
		hasFill := f.HasFillFG || !f.FillFGBBox.Empty()
		targetPTS := f.FillPTS

		sample, sampleFound := samples[targetPTS]
		held := false
		missing := !sampleFound
		early := false
		used := sample

		switch {
		case sampleFound && sample.hasKey:
			copy := sample
			last = &copy
		case hasFill && last != nil:
			used = *last
			held = true
		case hasFill:
			early = true
		default:
			last = nil
		}

		f.HasFillFG = hasFill
		f.HasKey = used.hasKey
		if !held {
			f.KeyBBox = used.bbox
		} else {
			f.KeyBBox = last.bbox
		}
		if !f.HasKey {
			f.KeyBBox = Box{}
		}
		f.KeyPTS = targetPTS
		if held {
			f.KeyPTS = last.pts
		}
		f.TimingOffset = 0
		f.HalfFrame = false
		f.CropShift = Point{}
		f.CropAligned = !missing
		f.MissingKey = missing
		f.Held = held
		f.EarlyRelease = early
		f.EdgeFlicker = measuredEdge

		f.BBoxMismatch = bboxMismatch(
			f.FillFGBBox, f.HasFillFG, f.KeyBBox, f.HasKey,
		)
		f.Coherent = false
		switch {
		case missing:
			f.Coherent = false
		case !f.HasFillFG && !f.HasKey:
			f.Coherent = true
		case f.HasFillFG && f.HasKey:
			f.Coherent = f.BBoxMismatch == (Point{})
		}

		if f.HasFillFG && f.HasKey {
			if held {
				f.AlphaCoverage = last.alpha
				f.EdgePixels = last.edges
			}
		} else {
			f.AlphaCoverage = 0
			f.EdgePixels = 0
		}

		f.Flags = nil
		if missing {
			addFlag(f, FlagMissingKey)
		}
		if early {
			addFlag(f, FlagEarlyRelease)
		}
		if measuredEdge {
			addFlag(f, FlagEdgeFlicker)
		}
		if held {
			addFlag(f, FlagKeyHeld)
		}
		if !f.Coherent && !missing {
			addFlag(f, FlagAlphaRGB)
		}
	})
}
