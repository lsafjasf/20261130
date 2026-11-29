package align

import (
	"fmt"
	"math"
	"sort"

	"focusaudit/internal/focusio"
)

// Config controls temporal alignment tolerances.
type Config struct {
	// MaxGapSeconds is the largest allowed distance between a pull event
	// timestamp and the timestamp of its anchor frame.
	MaxGapSeconds float64
}

// Window is the half-open frame range [StartIndex, EndIndex) during which
// one pull is expected to settle. Indices reference Result.Frames.
type Window struct {
	PullID     string
	StartIndex int
	EndIndex   int
	StartTimeS float64
	EndTimeS   float64
}

// PullAlignment is the alignment outcome for one focus-pull event.
type PullAlignment struct {
	Pull             focusio.PullEvent
	Window           Window
	AnchorFrame      *focusio.Frame
	AnchorGapSeconds float64
	Mapped           bool
	UnmappedReason   string
}

// Result is the full alignment of the external log against frame data.
type Result struct {
	Pulls     []PullAlignment
	Windows   []Window
	FramePull map[int]string // frame number -> owning pull id, "" before first window
	Frames    []focusio.Frame
	FirstTime float64
	LastTime  float64
}

const (
	ReasonOutsideRange = "outside_frame_range"
	ReasonNoAnchor     = "no_frame_within_gap"
)

// Align sorts the inputs, anchors every pull to its nearest frame, and
// partitions the sorted frame slice into non-overlapping per-pull windows.
// Pulls that cannot be anchored are retained with an explicit reason.
func Align(pulls []focusio.PullEvent, frames []focusio.Frame, config Config) (Result, error) {
	if config.MaxGapSeconds < 0 {
		return Result{}, fmt.Errorf("align: max gap must be non-negative")
	}
	if len(pulls) == 0 {
		return Result{}, fmt.Errorf("align: no pull events")
	}
	if len(frames) == 0 {
		return Result{}, fmt.Errorf("align: no frames")
	}

	sortedPulls := append([]focusio.PullEvent(nil), pulls...)
	sort.SliceStable(sortedPulls, func(i, j int) bool {
		return sortedPulls[i].TimeSeconds < sortedPulls[j].TimeSeconds
	})
	sortedFrames := append([]focusio.Frame(nil), frames...)
	sort.SliceStable(sortedFrames, func(i, j int) bool {
		return sortedFrames[i].TimeSeconds < sortedFrames[j].TimeSeconds
	})

	frameCount := len(sortedFrames)
	result := Result{
		FramePull: make(map[int]string, frameCount),
		Frames:    sortedFrames,
		FirstTime: sortedFrames[0].TimeSeconds,
		LastTime:  sortedFrames[frameCount-1].TimeSeconds,
	}

	type anchored struct {
		alignment PullAlignment
		anchorIdx int
	}
	anchors := make([]anchored, 0, len(sortedPulls))
	for _, pull := range sortedPulls {
		alignment := PullAlignment{Pull: pull}
		anchorIdx := -1
		if pull.TimeSeconds < result.FirstTime || pull.TimeSeconds > result.LastTime {
			alignment.UnmappedReason = ReasonOutsideRange
		} else if anchor, gap, index, ok := nearestFrame(sortedFrames, pull.TimeSeconds, config.MaxGapSeconds); ok {
			anchorCopy := anchor
			alignment.AnchorFrame = &anchorCopy
			alignment.AnchorGapSeconds = gap
			alignment.Mapped = true
			anchorIdx = index
		} else {
			alignment.UnmappedReason = ReasonNoAnchor
		}
		anchors = append(anchors, anchored{alignment: alignment, anchorIdx: anchorIdx})
	}

	for position, entry := range anchors {
		start := entry.anchorIdx
		if start < 0 {
			start = frameCount // unmapped pulls own no frames
		}
		end := frameCount
		if position+1 < len(anchors) {
			nextPull := anchors[position+1].alignment.Pull
			nextBoundary := firstFrameAtOrAfter(sortedFrames, nextPull.TimeSeconds)
			if nextBoundary < 0 {
				nextBoundary = frameCount
			}
			if anchors[position+1].anchorIdx >= 0 {
				end = anchors[position+1].anchorIdx
			} else if nextBoundary > start {
				end = nextBoundary
			}
		}
		if start >= frameCount {
			end = start
		}
		window := Window{
			PullID:     entry.alignment.Pull.ID,
			StartIndex: start,
			EndIndex:   end,
		}
		if start < frameCount {
			window.StartTimeS = sortedFrames[start].TimeSeconds
		} else {
			window.StartTimeS = math.NaN()
		}
		if end > start && end <= frameCount {
			window.EndTimeS = sortedFrames[end-1].TimeSeconds
		} else {
			window.EndTimeS = math.NaN()
		}
		entry.alignment.Window = window
		result.Pulls = append(result.Pulls, entry.alignment)
		result.Windows = append(result.Windows, window)
	}

	for frameIndex, frame := range sortedFrames {
		owner := ""
		for _, window := range result.Windows {
			if frameIndex >= window.StartIndex && frameIndex < window.EndIndex {
				owner = window.PullID
				break
			}
		}
		result.FramePull[frame.Number] = owner
	}
	return result, nil
}

func nearestFrame(frames []focusio.Frame, timeSeconds, maxGap float64) (focusio.Frame, float64, int, bool) {
	right := sort.Search(len(frames), func(i int) bool {
		return frames[i].TimeSeconds >= timeSeconds
	})
	left := right - 1

	bestIndex := -1
	bestGap := math.Inf(1)
	consider := func(index int) {
		if index < 0 || index >= len(frames) {
			return
		}
		gap := math.Abs(frames[index].TimeSeconds - timeSeconds)
		if gap < bestGap || (gap == bestGap && bestIndex >= 0 && frames[index].Number < frames[bestIndex].Number) {
			bestGap = gap
			bestIndex = index
		}
	}
	consider(left)
	consider(right)
	if bestIndex < 0 || bestGap > maxGap {
		return focusio.Frame{}, 0, -1, false
	}
	return frames[bestIndex], bestGap, bestIndex, true
}

func firstFrameAtOrAfter(frames []focusio.Frame, timeSeconds float64) int {
	index := sort.Search(len(frames), func(i int) bool {
		return frames[i].TimeSeconds >= timeSeconds
	})
	if index == len(frames) {
		return -1
	}
	return index
}
