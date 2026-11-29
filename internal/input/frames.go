package input

import (
	"fmt"
	"math"
	"sort"

	"horizoncal/internal/model"
)

type FrameOptions struct {
	ExposureDelayNS int64
}

// LoadFrames reads video frame metadata. If scanout_ns is absent, scanout is
// base + exposure_delay + exposure_ns + readout_ns, where base is
// exposure_start_ns when present and pts_ns otherwise.
func LoadFrames(path string, opts FrameOptions) ([]model.Frame, error) {
	t, err := readTable(path)
	if err != nil {
		return nil, err
	}

	v := frameColumns{index: -1, scanout: -1, expStart: -1, pts: -1,
		exposure: -1, readout: -1, horizon: -1, scanoutSeconds: false}
	headerless := !t.hasHeader()
	if headerless {
		if len(t.header) < 2 {
			return nil, fmt.Errorf("%s: headerless frames need at least pts_ns,horizon_deg", path)
		}
		v.pts, v.horizon = 0, 1
		if len(t.header) >= 5 {
			v.index, v.exposure, v.readout = 0, 2, 3
			v.horizon = 4
		}
	} else {
		v = findFrameColumns(t)
		if v.horizon < 0 || (v.pts < 0 && v.scanout < 0 && v.expStart < 0) {
			return nil, fmt.Errorf("%s: frames need horizon_deg and one of scanout_ns, exposure_start_ns, pts_ns", path)
		}
	}

	frames := make([]model.Frame, 0, len(t.rows))
	for i, row := range t.rows {
		f, err := parseFrame(t, row, i, v, opts)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		frames = append(frames, f)
	}
	if err := normalizeFrames(frames, v.index >= 0); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return frames, nil
}

type frameColumns struct {
	index, scanout, expStart, pts, exposure, readout, horizon int
	scanoutSeconds, expStartSeconds, ptsSeconds               bool
	indexName, scanoutName, expStartName, ptsName             string
}

func findFrameColumns(t *table) frameColumns {
	v := frameColumns{index: -1, scanout: -1, expStart: -1, pts: -1,
		exposure: -1, readout: -1, horizon: -1}
	v.index = t.col("frame_index", "frame", "index", "frame_id")
	v.horizon = t.col("horizon_deg", "horizon", "measured_roll_deg", "roll_obs_deg")
	v.exposure = t.col("exposure_ns", "exposure_duration_ns", "shutter_ns")
	v.readout = t.col("readout_ns", "readout_delay_ns", "scanout_delay_ns")
	if c := t.col("scanout_ns", "scanout_time_ns", "readout_time_ns"); c >= 0 {
		v.scanout, v.scanoutName = c, t.header[c]
	} else if c := t.col("scanout_s", "scanout_time_s"); c >= 0 {
		v.scanout, v.scanoutSeconds, v.scanoutName = c, true, t.header[c]
	}
	if c := t.col("exposure_start_ns", "shutter_start_ns", "capture_ns"); c >= 0 {
		v.expStart, v.expStartName = c, t.header[c]
	} else if c := t.col("exposure_start_s", "shutter_start_s"); c >= 0 {
		v.expStart, v.expStartSeconds, v.expStartName = c, true, t.header[c]
	}
	if c := t.col("pts_ns", "frame_ts_ns", "capture_ts_ns"); c >= 0 {
		v.pts, v.ptsName = c, t.header[c]
	} else if c := t.col("pts_s", "frame_ts_s", "capture_ts_s", "pts", "timestamp_s"); c >= 0 {
		v.pts, v.ptsSeconds, v.ptsName = c, true, t.header[c]
	}
	return v
}

func parseFrame(t *table, row []string, rowNo int, v frameColumns, opts FrameOptions) (model.Frame, error) {
	var f model.Frame
	f.Index = rowNo + 1
	if v.index >= 0 {
		n, err := parseIntCell(t.value(row, v.index), "frame_index", rowNo)
		if err != nil {
			return f, err
		}
		f.Index = int(n)
	}
	if v.exposure >= 0 && t.value(row, v.exposure) != "" {
		n, err := parseIntCell(t.value(row, v.exposure), "exposure_ns", rowNo)
		if err != nil {
			return f, err
		}
		f.ExposureNS = n
	}
	if v.readout >= 0 && t.value(row, v.readout) != "" {
		n, err := parseIntCell(t.value(row, v.readout), "readout_ns", rowNo)
		if err != nil {
			return f, err
		}
		f.ReadoutNS = n
	}
	var err error
	f.HorizonDeg, err = parseFloatCell(t.value(row, v.horizon), "horizon_deg", rowNo)
	if err != nil {
		return f, err
	}
	if math.IsNaN(f.HorizonDeg) {
		return f, fmt.Errorf("row %d: horizon_deg is NaN", rowNo+1)
	}

	base := int64(0)
	hasBase := false
	if v.expStart >= 0 && t.value(row, v.expStart) != "" {
		n, err := parseTimeCell(t.value(row, v.expStart), v.expStartSeconds, rowNo, v.expStartName)
		if err != nil {
			return f, err
		}
		base, hasBase = n, true
	}
	if v.pts >= 0 && t.value(row, v.pts) != "" {
		n, err := parseTimeCell(t.value(row, v.pts), v.ptsSeconds, rowNo, v.ptsName)
		if err != nil {
			return f, err
		}
		f.PTSNS = n
		if !hasBase {
			base, hasBase = n, true
		}
	}
	if v.scanout >= 0 && t.value(row, v.scanout) != "" {
		n, err := parseTimeCell(t.value(row, v.scanout), v.scanoutSeconds, rowNo, v.scanoutName)
		if err != nil {
			return f, err
		}
		f.ScanoutNS = n
	} else {
		if !hasBase {
			return f, fmt.Errorf("row %d: no frame timestamp", rowNo+1)
		}
		f.ScanoutNS = base + opts.ExposureDelayNS + f.ExposureNS + f.ReadoutNS
	}
	if f.PTSNS == 0 {
		f.PTSNS = f.ScanoutNS - opts.ExposureDelayNS - f.ExposureNS - f.ReadoutNS
	}
	return f, nil
}

func normalizeFrames(frames []model.Frame, useIndex bool) error {
	if len(frames) < 2 {
		return fmt.Errorf("need at least two video frames")
	}
	sort.SliceStable(frames, func(i, j int) bool {
		if frames[i].ScanoutNS == frames[j].ScanoutNS {
			return frames[i].Index < frames[j].Index
		}
		return frames[i].ScanoutNS < frames[j].ScanoutNS
	})
	for i := range frames {
		if i > 0 {
			if frames[i].ScanoutNS <= frames[i-1].ScanoutNS {
				return fmt.Errorf("duplicate scanout timestamp %d", frames[i].ScanoutNS)
			}
			frames[i].HorizonDeg = unwrapPair(frames[i-1].HorizonDeg, frames[i].HorizonDeg)
		}
		if frames[i].ScanoutNS <= 0 {
			return fmt.Errorf("frame %d has invalid scanout time", frames[i].Index)
		}
	}
	period := medianFramePeriod(frames)
	if period <= 0 {
		return fmt.Errorf("cannot determine nominal frame period")
	}
	for i := 1; i < len(frames); i++ {
		if frames[i].ScanoutNS <= frames[i-1].ScanoutNS {
			return fmt.Errorf("scanout timestamps are not strictly increasing")
		}
		droppedByIndex := 0
		if useIndex && frames[i].Index > frames[i-1].Index {
			droppedByIndex = frames[i].Index - frames[i-1].Index - 1
		}
		droppedByPTS := int(math.Round(float64(frames[i].PTSNS-frames[i-1].PTSNS)/float64(period))) - 1
		if droppedByPTS < 0 {
			droppedByPTS = 0
		}
		dropped := droppedByIndex
		if droppedByPTS > dropped {
			dropped = droppedByPTS
		}
		if dropped > 0 {
			frames[i].GapBefore = true
			frames[i].DroppedBefore = dropped
		}
	}
	return nil
}

func medianFramePeriod(frames []model.Frame) int64 {
	if len(frames) < 2 {
		return 0
	}
	d := make([]int64, 0, len(frames)-1)
	for i := 1; i < len(frames); i++ {
		if v := frames[i].PTSNS - frames[i-1].PTSNS; v > 0 {
			d = append(d, v)
		}
	}
	if len(d) == 0 {
		return 0
	}
	sort.Slice(d, func(i, j int) bool { return d[i] < d[j] })
	return d[len(d)/2]
}
