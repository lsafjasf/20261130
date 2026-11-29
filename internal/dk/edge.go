package dk

// detectEdgeFlicker looks for an isolated edge-count spike between two
// mutually consistent neighbours. This catches field-parity pulsing without
// treating normal subtitle motion from blank to visible as flicker.
func detectEdgeFlicker(r *Report, opt Options) {
	fields := flatten(r)
	for i := 1; i+1 < len(fields); i++ {
		prev, cur, next := fields[i-1], fields[i], fields[i+1]
		if !visible(prev) || !visible(cur) || !visible(next) {
			continue
		}
		neighbourLimit := maxInt(
			opt.EdgeFlickerMinPixels,
			int(float64(maxInt(prev.EdgePixels, next.EdgePixels))*opt.EdgeFlickerRatio),
		)
		if intAbs(prev.EdgePixels-next.EdgePixels) > neighbourLimit {
			continue
		}
		limit := maxInt(
			opt.EdgeFlickerMinPixels,
			int(float64(maxInt(prev.EdgePixels, next.EdgePixels))*opt.EdgeFlickerRatio),
		)
		if intAbs(cur.EdgePixels-prev.EdgePixels) > limit &&
			intAbs(cur.EdgePixels-next.EdgePixels) > limit {
			cur.EdgeFlicker = true
			addFlag(cur, FlagEdgeFlicker)
		}
	}
}

func flatten(r *Report) []*Field {
	var out []*Field
	for fi := range r.Frames {
		for ki := range r.Frames[fi].Fields {
			out = append(out, &r.Frames[fi].Fields[ki])
		}
	}
	return out
}

func visible(f *Field) bool {
	return f.HasFillFG && f.HasKey && f.AlphaCoverage > 0
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func intAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
