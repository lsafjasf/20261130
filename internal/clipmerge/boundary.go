package clipmerge

import "fmt"

func analyzeBoundary(prev, next preparedClip, tb Timebase) (Boundary, trimDecision, error) {
	prevEnd := prev.startAbs + prev.valid
	overlap := prevEnd - next.startAbs
	if overlap < 0 {
		overlap = 0
	}
	gap := next.startAbs - prevEnd
	if gap < 0 {
		gap = 0
	}
	b := Boundary{
		PreviousClip:        prev.ID,
		NextClip:            next.ID,
		PreviousEndTimecode: FormatTimecode(prevEnd, tb, prev.start.Drop),
		NextStartTimecode:   FormatTimecode(next.startAbs, tb, next.start.Drop),
		OverlapFrames:       overlap,
		GapFrames:           gap,
		PowerLoss:           prev.power,
		ExcludedTailBytes:   prev.Size - prev.good,
		MissingFrames:       prev.DurationFrames - prev.valid,
	}
	hashKnown := prev.Tail != nil && next.Head != nil
	hashesEqual := hashKnown && prev.Tail.SHA256 == next.Head.SHA256
	var trim trimDecision

	if overlap > 0 {
		if !hashKnown {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				"both tail and head probes are required")
		}
		if !hashesEqual {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				"SHA-256 values differ")
		}
		if prev.Tail.Frames != overlap || next.Head.Frames != overlap {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				fmt.Sprintf("tail_frames=%d head_frames=%d", prev.Tail.Frames, next.Head.Frames))
		}
		if prev.tailAbs != next.startAbs || next.headAbs != next.startAbs {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				"probe timecodes do not identify the exact overlap interval")
		}
		if next.Head.Offset != 0 {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				"head probe must begin at byte 0 so a contiguous range can be emitted")
		}
		if overlap >= next.valid {
			return Boundary{}, trimDecision{}, overlapError(prev, next, overlap,
				"overlap would consume the entire next clip")
		}
		b.Kind = KindTrueOverlap
		b.VerifiedSHA256 = true
		b.TrimmedFrames = overlap
		b.TrimmedBytes = next.Head.Bytes
		b.Note = "hash-verified temporal overlap; duplicate head removed"
		trim = trimDecision{frames: overlap, bytes: next.Head.Bytes}
		return b, trim, nil
	}

	if hashesEqual && gap == 0 && prev.Tail.Frames == 1 && next.Head.Frames == 1 &&
		prev.tailAbs == prevEnd-1 && next.headAbs == next.startAbs {
		if next.Head.Offset != 0 {
			return Boundary{}, trimDecision{}, fmt.Errorf(
				"clips %q -> %q: duplicate-frame head must begin at byte 0", prev.ID, next.ID)
		}
		if next.valid <= 1 {
			return Boundary{}, trimDecision{}, fmt.Errorf(
				"clips %q -> %q: dropping duplicate frame would consume the whole clip", prev.ID, next.ID)
		}
		b.Kind = KindCameraDuplicateFrame
		b.VerifiedSHA256 = true
		b.TrimmedFrames = 1
		b.TrimmedBytes = next.Head.Bytes
		b.Note = "identical one-frame probes at adjacent timecodes; camera duplicate dropped"
		trim = trimDecision{frames: 1, bytes: next.Head.Bytes}
		return b, trim, nil
	}

	switch {
	case prev.power:
		b.Kind = KindPowerLossTruncation
		b.Note = "previous clip is marked power_loss; unverified tail bytes are excluded"
	case gap > 0:
		b.Kind = KindGap
		b.Note = "no overlap; timecode gap remains"
	default:
		b.Kind = KindCleanJoin
		b.Note = "no overlap or duplicate frame detected"
	}
	return b, trim, nil
}

func overlapError(prev, next preparedClip, frames int64, reason string) error {
	return fmt.Errorf(
		"clips %q -> %q: timecode indicates %d overlapping frame(s), but %s; refuse to trim without an exact hash match",
		prev.ID, next.ID, frames, reason)
}
