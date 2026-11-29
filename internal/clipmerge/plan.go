package clipmerge

import (
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
)

type preparedClip struct {
	Clip
	start    Timecode
	head     Timecode
	tail     Timecode
	startAbs int64
	endAbs   int64
	headAbs  int64
	tailAbs  int64
	valid    int64
	good     int64
	power    bool
}

type trimDecision struct {
	frames int64
	bytes  int64
}

// Build validates the manifest and returns a deterministic reconstruction plan.
func Build(m *Manifest) (*Report, error) {
	if m == nil {
		return nil, fmt.Errorf("manifest is nil")
	}
	tb, err := ParseFrameRate(m.FrameRate)
	if err != nil {
		return nil, err
	}
	if len(m.Clips) == 0 {
		return nil, fmt.Errorf("manifest has no clips")
	}
	clips, err := prepareClips(m.Clips, tb)
	if err != nil {
		return nil, err
	}
	trims := make(map[int]trimDecision, len(clips))
	boundaries := make([]Boundary, 0, len(clips)-1)
	for i := 1; i < len(clips); i++ {
		b, trim, err := analyzeBoundary(clips[i-1], clips[i], tb)
		if err != nil {
			return nil, err
		}
		boundaries = append(boundaries, b)
		if trim.frames != 0 || trim.bytes != 0 {
			trims[i] = trim
		}
	}
	return buildReport(clips, trims, boundaries, tb)
}

func prepareClips(clips []Clip, tb Timebase) ([]preparedClip, error) {
	prepared := make([]preparedClip, 0, len(clips))
	seenID := make(map[string]bool, len(clips))
	seenSeq := make(map[int64]string, len(clips))
	for i := range clips {
		c := clips[i]
		name := strings.TrimSpace(c.ID)
		if name == "" {
			return nil, fmt.Errorf("clips[%d]: clip id is empty", i)
		}
		if seenID[name] {
			return nil, fmt.Errorf("clip %q: duplicate clip id", name)
		}
		seenID[name] = true
		if other, ok := seenSeq[c.Sequence]; ok {
			return nil, fmt.Errorf("clip %q: sequence %d is also used by %q", name, c.Sequence, other)
		}
		seenSeq[c.Sequence] = name
		if strings.TrimSpace(c.Path) == "" {
			return nil, fmt.Errorf("clip %q: path is empty", name)
		}
		if c.Size <= 0 {
			return nil, fmt.Errorf("clip %q: size must be positive", name)
		}
		if c.DurationFrames <= 0 {
			return nil, fmt.Errorf("clip %q: duration_frames must be positive", name)
		}
		valid := c.ValidFrames
		if valid == 0 {
			valid = c.DurationFrames
		}
		if valid <= 0 || valid > c.DurationFrames {
			return nil, fmt.Errorf("clip %q: valid_frames must be in 1..duration_frames", name)
		}
		good := c.GoodBytes
		if good == 0 {
			good = c.Size
		}
		if good <= 0 || good > c.Size {
			return nil, fmt.Errorf("clip %q: good_bytes must be in 1..size", name)
		}
		start, err := ParseTimecode(c.StartTimecode, tb)
		if err != nil {
			return nil, fmt.Errorf("clip %q: %w", name, err)
		}
		p := preparedClip{Clip: c, start: start, valid: valid, good: good}
		state := strings.ToLower(strings.TrimSpace(c.EndState))
		if state == "" {
			state = "clean"
		}
		switch state {
		case "clean", "unknown":
		case "power_loss", "truncated", "power-loss":
			p.power = true
		default:
			return nil, fmt.Errorf("clip %q: unsupported end_state %q", name, c.EndState)
		}
		if p.Head != nil {
			probe, tc, err := prepareProbe(name, "head", *p.Head, c.Size, tb)
			if err != nil {
				return nil, err
			}
			if tc.Drop != start.Drop {
				return nil, fmt.Errorf("clip %q: head uses a different drop-frame notation than start_timecode", name)
			}
			p.Head, p.head = &probe, tc
		}
		if p.Tail != nil {
			probe, tc, err := prepareProbe(name, "tail", *p.Tail, c.Size, tb)
			if err != nil {
				return nil, err
			}
			if tc.Drop != start.Drop {
				return nil, fmt.Errorf("clip %q: tail uses a different drop-frame notation than start_timecode", name)
			}
			p.Tail, p.tail = &probe, tc
		}
		prepared = append(prepared, p)
	}
	sort.SliceStable(prepared, func(i, j int) bool {
		if prepared[i].Sequence != prepared[j].Sequence {
			return prepared[i].Sequence < prepared[j].Sequence
		}
		return prepared[i].start.Frames < prepared[j].start.Frames
	})
	drop := prepared[0].start.Drop
	for i := range prepared {
		if prepared[i].start.Drop != drop {
			return nil, fmt.Errorf("clip %q: drop-frame and non-drop timecodes cannot be mixed", prepared[i].ID)
		}
	}
	day := tb.framesPerDay(drop)
	var previousStart int64
	for i := range prepared {
		p := &prepared[i]
		if i == 0 {
			p.startAbs = p.start.Frames
		} else {
			p.startAbs = alignFrame(p.start.Frames, previousStart, day)
			if p.startAbs < previousStart {
				return nil, fmt.Errorf("clip %q: sequence/timecode order disagree (start %s is before previous clip)",
					p.ID, p.StartTimecode)
			}
		}
		previousStart = p.startAbs
		p.endAbs = p.startAbs + p.valid
		if p.Head != nil {
			p.headAbs = alignFrame(p.head.Frames, p.startAbs, day)
			if p.headAbs != p.startAbs {
				return nil, fmt.Errorf("clip %q: head timecode %s does not match clip start %s",
					p.ID, p.Head.Timecode, p.StartTimecode)
			}
		}
		if p.Tail != nil {
			p.tailAbs = alignFrame(p.tail.Frames, p.startAbs, day)
			if p.tailAbs < p.startAbs || p.tailAbs+p.Tail.Frames > p.startAbs+p.DurationFrames {
				return nil, fmt.Errorf("clip %q: tail probe is outside clip timecode span", p.ID)
			}
		}
	}
	return prepared, nil
}

func prepareProbe(clipName, side string, p Probe, fileSize int64, tb Timebase) (Probe, Timecode, error) {
	if p.Offset < 0 || p.Bytes <= 0 || p.Offset > fileSize || p.Bytes > fileSize-p.Offset {
		return Probe{}, Timecode{}, fmt.Errorf("clip %q: %s byte range is outside file", clipName, side)
	}
	if p.Frames <= 0 {
		return Probe{}, Timecode{}, fmt.Errorf("clip %q: %s.frames must be positive", clipName, side)
	}
	tc, err := ParseTimecode(p.Timecode, tb)
	if err != nil {
		return Probe{}, Timecode{}, fmt.Errorf("clip %q: %s: %w", clipName, side, err)
	}
	hash := strings.ToLower(strings.TrimSpace(p.SHA256))
	if strings.HasPrefix(hash, "sha256:") {
		hash = strings.TrimSpace(hash[len("sha256:"):])
	}
	raw, err := hex.DecodeString(hash)
	if err != nil || len(raw) != 32 {
		return Probe{}, Timecode{}, fmt.Errorf("clip %q: %s.sha256 must be 64 hex characters", clipName, side)
	}
	p.SHA256 = hex.EncodeToString(raw)
	return p, tc, nil
}
