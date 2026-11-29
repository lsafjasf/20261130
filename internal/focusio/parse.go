package focusio

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

func cleanHeader(value string) string {
	return strings.ToLower(strings.TrimSpace(strings.TrimPrefix(value, "\ufeff")))
}

func indexMap(headers []string) map[string]int {
	out := make(map[string]int, len(headers))
	for i, header := range headers {
		out[cleanHeader(header)] = i
	}
	return out
}

func field(row []string, columns map[string]int, name string) (string, bool) {
	index, ok := columns[name]
	if !ok || index >= len(row) {
		return "", false
	}
	return strings.TrimSpace(row[index]), true
}

func parseFloat(value string) (float64, error) {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	switch lower {
	case "inf", "+inf", "infinity", "+infinity":
		return math.Inf(1), nil
	case "-inf", "-infinity":
		return math.Inf(-1), nil
	}
	return strconv.ParseFloat(value, 64)
}

func requiredFloat(row []string, columns map[string]int, name, file string, record int) (float64, error) {
	raw, ok := field(row, columns, name)
	if !ok || raw == "" {
		return 0, fmt.Errorf("%s row %d: missing %q column", file, record, name)
	}
	value, err := parseFloat(raw)
	if err != nil {
		return 0, fmt.Errorf("%s row %d: invalid %s %q: %w", file, record, name, raw, err)
	}
	return value, nil
}

func optionalFloat(row []string, columns map[string]int, name string) (float64, bool, error) {
	raw, ok := field(row, columns, name)
	if !ok || raw == "" {
		return 0, false, nil
	}
	value, err := parseFloat(raw)
	if err != nil {
		return 0, false, fmt.Errorf("invalid %s %q: %w", name, raw, err)
	}
	return value, true, nil
}

func newReader(input io.Reader) *csv.Reader {
	reader := csv.NewReader(bufio.NewReader(input))
	reader.TrimLeadingSpace = true
	reader.FieldsPerRecord = -1
	return reader
}

// ParsePulls reads the focus-puller event log CSV.
// Required columns: pull_id,time_s,from_distance_m,to_distance_m.
// Empty from_distance_m means the starting distance was not recorded.
func ParsePulls(input io.Reader) ([]PullEvent, error) {
	reader := newReader(input)
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("pull log: %w", err)
	}
	columns := indexMap(headers)

	var pulls []PullEvent
	for record := 2; ; record++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("pull log row %d: %w", record, err)
		}
		if isBlank(row) {
			continue
		}
		event := PullEvent{}
		if id, ok := field(row, columns, "pull_id"); ok && id != "" {
			event.ID = id
		} else {
			event.ID = fmt.Sprintf("pull-%d", record-1)
		}
		if event.TimeSeconds, err = requiredFloat(row, columns, "time_s", "pull log", record); err != nil {
			return nil, err
		}
		if event.ToDistance, err = requiredFloat(row, columns, "to_distance_m", "pull log", record); err != nil {
			return nil, err
		}
		if from, ok := field(row, columns, "from_distance_m"); ok && from != "" {
			if event.FromDistance, err = parseFloat(from); err != nil {
				return nil, fmt.Errorf("pull log row %d: invalid from_distance_m %q: %w", record, from, err)
			}
			event.HasFrom = true
		}
		pulls = append(pulls, event)
	}
	if len(pulls) == 0 {
		return nil, fmt.Errorf("pull log: no events found")
	}
	return pulls, nil
}

func isBlank(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}
	return true
}

// ParseFrames reads per-frame camera metadata.
// Required columns: frame,time_s,focus_mark; focal_length_mm may be empty.
func ParseFrames(input io.Reader) ([]Frame, error) {
	reader := newReader(input)
	headers, err := reader.Read()
	if err != nil {
		return nil, fmt.Errorf("frame log: %w", err)
	}
	columns := indexMap(headers)

	var frames []Frame
	seenNumbers := map[int]bool{}
	for record := 2; ; record++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("frame log row %d: %w", record, err)
		}
		if isBlank(row) {
			continue
		}
		frame := Frame{FocusMark: -1}
		frameNumber, err := requiredFloat(row, columns, "frame", "frame log", record)
		if err != nil {
			return nil, err
		}
		frame.Number = int(frameNumber)
		if seenNumbers[frame.Number] {
			return nil, fmt.Errorf("frame log row %d: duplicate frame number %d", record, frame.Number)
		}
		seenNumbers[frame.Number] = true
		if frame.TimeSeconds, err = requiredFloat(row, columns, "time_s", "frame log", record); err != nil {
			return nil, err
		}
		rawMark, ok := field(row, columns, "focus_mark")
		if !ok {
			return nil, fmt.Errorf("frame log row %d: missing focus_mark column", record)
		}
		if rawMark != "" {
			mark, err := strconv.Atoi(rawMark)
			if err != nil {
				return nil, fmt.Errorf("frame log row %d: invalid focus_mark %q: %w", record, rawMark, err)
			}
			frame.FocusMark = mark
		}
		if frame.FocalLengthMM, frame.HasFocalLength, err = optionalFloat(row, columns, "focal_length_mm"); err != nil {
			return nil, fmt.Errorf("frame log row %d: %w", record, err)
		}
		frames = append(frames, frame)
	}
	if len(frames) == 0 {
		return nil, fmt.Errorf("frame log: no frames found")
	}
	return frames, nil
}

// ParseLensSpec reads the discrete distance-step calibration table.
// Required columns: mark_index,distance_m,expected_focal_mm;
// focal_tolerance_mm and label are optional. A comment line
// "# default_tolerance_mm=0.3" sets the fallback tolerance.
func ParseLensSpec(input io.Reader, name string) (LensSpec, error) {
	reader := newReader(input)
	spec := LensSpec{Name: name}

	var headers []string
	for {
		row, err := reader.Read()
		if err != nil {
			return spec, fmt.Errorf("lens spec: %w", err)
		}
		if isBlank(row) {
			continue
		}
		if len(row) > 0 && strings.HasPrefix(strings.TrimSpace(row[0]), "#") {
			applySpecComment(&spec, row[0])
			continue
		}
		headers = row
		break
	}
	columns := indexMap(headers)

	for record := 2; ; record++ {
		row, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return spec, fmt.Errorf("lens spec row %d: %w", record, err)
		}
		if isBlank(row) {
			continue
		}
		if len(row) > 0 && strings.HasPrefix(strings.TrimSpace(row[0]), "#") {
			applySpecComment(&spec, row[0])
			continue
		}
		indexValue, err := requiredFloat(row, columns, "mark_index", "lens spec", record)
		if err != nil {
			return spec, err
		}
		distance, err := requiredFloat(row, columns, "distance_m", "lens spec", record)
		if err != nil {
			return spec, err
		}
		expected, err := requiredFloat(row, columns, "expected_focal_mm", "lens spec", record)
		if err != nil {
			return spec, err
		}
		mark := Mark{
			Index:           int(indexValue),
			DistanceM:       distance,
			ExpectedFocalMM: expected,
		}
		if label, ok := field(row, columns, "label"); ok {
			mark.Label = label
		}
		if tolerance, ok, err := optionalFloat(row, columns, "focal_tolerance_mm"); err != nil {
			return spec, fmt.Errorf("lens spec row %d: %w", record, err)
		} else if ok {
			mark.FocalToleranceMM = tolerance
		} else {
			mark.FocalToleranceMM = spec.DefaultToleranceMM
		}
		spec.Marks = append(spec.Marks, mark)
	}
	if len(spec.Marks) == 0 {
		return spec, fmt.Errorf("lens spec: no marks found")
	}
	for _, mark := range spec.Marks {
		if mark.FocalToleranceMM <= 0 {
			return spec, fmt.Errorf("lens spec: mark %d has no positive focal tolerance and no default was set", mark.Index)
		}
	}
	return spec, nil
}

func applySpecComment(spec *LensSpec, comment string) {
	body := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(comment), "#"))
	key, value, ok := strings.Cut(body, "=")
	if !ok {
		return
	}
	if cleanHeader(key) == "default_tolerance_mm" {
		if parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
			spec.DefaultToleranceMM = parsed
		}
	}
}
