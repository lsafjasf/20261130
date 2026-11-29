package lens

import (
	"fmt"
	"math"
	"sort"

	"focusaudit/internal/focusio"
)

// Validate checks the calibration table for usable, unique marks.
func Validate(spec focusio.LensSpec) error {
	seen := map[int]bool{}
	for _, mark := range spec.Marks {
		if seen[mark.Index] {
			return fmt.Errorf("lens spec: duplicate mark index %d", mark.Index)
		}
		seen[mark.Index] = true
		if !math.IsInf(mark.DistanceM, 1) && mark.DistanceM <= 0 {
			return fmt.Errorf("lens spec: mark %d has non-positive distance %v", mark.Index, mark.DistanceM)
		}
		if mark.ExpectedFocalMM <= 0 {
			return fmt.Errorf("lens spec: mark %d has non-positive expected focal length", mark.Index)
		}
	}
	return nil
}

// NearestMark maps a continuous target distance to the closest discrete
// lens mark. An infinite target matches the infinity mark when present,
// otherwise the farthest finite mark. Ties resolve to the smaller index.
func NearestMark(spec focusio.LensSpec, distance float64) (focusio.Mark, error) {
	if len(spec.Marks) == 0 {
		return focusio.Mark{}, fmt.Errorf("lens spec has no marks")
	}
	if focusio.IsInfinite(distance) {
		for _, mark := range spec.Marks {
			if focusio.IsInfinite(mark.DistanceM) {
				return mark, nil
			}
		}
		farthest := spec.Marks[0]
		for _, mark := range spec.Marks[1:] {
			if mark.DistanceM > farthest.DistanceM {
				farthest = mark
			}
		}
		return farthest, nil
	}

	best := spec.Marks[0]
	bestDelta := math.Abs(distance - best.DistanceM)
	for _, mark := range spec.Marks[1:] {
		delta := math.Abs(distance - mark.DistanceM)
		if delta < bestDelta || (delta == bestDelta && mark.Index < best.Index) {
			best = mark
			bestDelta = delta
		}
	}
	return best, nil
}

// SortedIndices returns the available discrete mark indices in ascending order.
func SortedIndices(spec focusio.LensSpec) []int {
	indices := make([]int, 0, len(spec.Marks))
	for _, mark := range spec.Marks {
		indices = append(indices, mark.Index)
	}
	sort.Ints(indices)
	return indices
}

// StepDistance reports how many discrete steps separate two mark indices
// when the lens is moved monotonically through the calibrated table.
func StepDistance(spec focusio.LensSpec, fromIndex, toIndex int) (int, error) {
	indices := SortedIndices(spec)
	fromPos := -1
	toPos := -1
	for position, index := range indices {
		switch index {
		case fromIndex:
			fromPos = position
		case toIndex:
			toPos = position
		}
	}
	if fromPos < 0 {
		return 0, fmt.Errorf("unknown focus mark %d", fromIndex)
	}
	if toPos < 0 {
		return 0, fmt.Errorf("unknown focus mark %d", toIndex)
	}
	return int(math.Abs(float64(toPos - fromPos))), nil
}
