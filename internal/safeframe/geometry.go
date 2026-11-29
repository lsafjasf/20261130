package safeframe

// detectGeometry recognizes monitor-overlay structure in one color mask.
// It only assembles geometry from straight runs; scattered color noise and
// photographed textures do not produce lines.
func detectGeometry(mask []bool, width, height int, cfg Config) Geometry {
	horizontal := clusterRuns(horizontalRuns(mask, width, height, cfg), true)
	vertical := clusterRuns(verticalRuns(mask, width, height, cfg), false)
	return Geometry{
		HorizontalLines: horizontal,
		VerticalLines:   vertical,
		SafetyFrame:     hasSafetyFrame(horizontal, vertical, width, height, cfg),
		CenterMark:      hasCenterMark(horizontal, vertical, width, height, cfg),
	}
}

type run struct {
	along      int
	start, end int
}

func horizontalRuns(mask []bool, width, height int, cfg Config) []run {
	var runs []run
	for y := 0; y < height; y++ {
		start := -1
		for x := 0; x <= width; x++ {
			on := x < width && mask[y*width+x]
			switch {
			case on && start < 0:
				start = x
			case !on && start >= 0:
				if x-start >= cfg.MinLinePixels {
					runs = append(runs, run{along: y, start: start, end: x})
				}
				start = -1
			}
		}
	}
	return runs
}

func verticalRuns(mask []bool, width, height int, cfg Config) []run {
	var runs []run
	for x := 0; x < width; x++ {
		start := -1
		for y := 0; y <= height; y++ {
			on := y < height && mask[y*width+x]
			switch {
			case on && start < 0:
				start = y
			case !on && start >= 0:
				if y-start >= cfg.MinLinePixels {
					runs = append(runs, run{along: x, start: start, end: y})
				}
				start = -1
			}
		}
	}
	return runs
}

// clusterRuns merges runs on adjacent fixed coordinates (thin overlay lines
// occupy two or three pixel rows/columns) into one representative line.
func clusterRuns(runs []run, horizontal bool) []Line {
	lines := make([]Line, 0, len(runs))
	for _, current := range runs {
		merged := false
		for i := range lines {
			line := &lines[i]
			adjacent := current.along >= line.Position-1 && current.along <= line.Position+1
			overlap := current.start <= line.End && current.end >= line.Start
			if adjacent && overlap {
				line.Start = minInt(line.Start, current.start)
				line.End = maxInt(line.End, current.end)
				line.Position = (line.Position + current.along) / 2
				line.Horizontal = horizontal
				merged = true
				break
			}
		}
		if !merged {
			lines = append(lines, Line{
				Horizontal: horizontal,
				Position:   current.along,
				Start:      current.start,
				End:        current.end,
			})
		}
	}
	return lines
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func absInt(a int) int {
	if a < 0 {
		return -a
	}
	return a
}

// hasSafetyFrame requires a symmetric inset rectangle: matched horizontal and
// vertical pairs whose margins mirror each other and whose spans connect.
func hasSafetyFrame(hLines, vLines []Line, width, height int, cfg Config) bool {
	marginX := int(cfg.InsetToleranceRel * float64(width))
	marginY := int(cfg.InsetToleranceRel * float64(height))
	minInsetX := maxInt(2, marginX)
	minInsetY := maxInt(2, marginY)
	for top := 0; top < len(hLines); top++ {
		for bottom := top + 1; bottom < len(hLines); bottom++ {
			upper, lower := hLines[top], hLines[bottom]
			if upper.Position < minInsetY || lower.Position > height-minInsetY {
				continue
			}
			if absInt(upper.Position-(height-lower.Position)) > marginY {
				continue
			}
			for left := 0; left < len(vLines); left++ {
				for right := left + 1; right < len(vLines); right++ {
					leftLine, rightLine := vLines[left], vLines[right]
					if leftLine.Position < minInsetX || rightLine.Position > width-minInsetX {
						continue
					}
					if absInt(leftLine.Position-(width-rightLine.Position)) > marginX {
						continue
					}
					if spansConnect(upper, lower, leftLine, rightLine, marginX, marginY) {
						return true
					}
				}
			}
		}
	}
	return false
}

func spansConnect(top, bottom, left, right Line, tolX, tolY int) bool {
	rectLeft, rectRight := left.Position, right.Position
	rectTop, rectBottom := top.Position, bottom.Position
	horizontalOK := top.Start <= rectLeft+tolX && top.End >= rectRight-tolX &&
		bottom.Start <= rectLeft+tolX && bottom.End >= rectRight-tolX
	verticalOK := left.Start <= rectTop+tolY && left.End >= rectBottom-tolY &&
		right.Start <= rectTop+tolY && right.End >= rectBottom-tolY
	return horizontalOK && verticalOK
}

// hasCenterMark requires opposing short segments crossing at frame center:
// a short horizontal and vertical line both straddling the center point.
func hasCenterMark(hLines, vLines []Line, width, height int, cfg Config) bool {
	centerX, centerY := width/2, height/2
	tolX := maxInt(2, int(cfg.InsetToleranceRel*float64(width)))
	tolY := maxInt(2, int(cfg.InsetToleranceRel*float64(height)))
	maxTickX := width / 6
	maxTickY := height / 6
	horizontalTick := false
	for _, line := range hLines {
		crossesCenter := line.Start <= centerX && line.End >= centerX &&
			absInt(line.Position-centerY) <= tolY
		short := line.End-line.Start <= maxTickX &&
			centerX-line.Start >= 2 && line.End-centerX >= 2
		if crossesCenter && short {
			horizontalTick = true
			break
		}
	}
	verticalTick := false
	for _, line := range vLines {
		crossesCenter := line.Start <= centerY && line.End >= centerY &&
			absInt(line.Position-centerX) <= tolX
		short := line.End-line.Start <= maxTickY &&
			centerY-line.Start >= 2 && line.End-centerY >= 2
		if crossesCenter && short {
			verticalTick = true
			break
		}
	}
	return horizontalTick && verticalTick
}
