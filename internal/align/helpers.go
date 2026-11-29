package align

import (
	"slatematch/internal/model"
	"slatematch/internal/parse"
)

func lessTake(a, b takeKey) bool {
	if ba, bb := parse.SceneBase(a.Scene), parse.SceneBase(b.Scene); ba != bb {
		// numeric ordering of scene bases
		if na, nb := atoiSafe(ba), atoiSafe(bb); na != nb {
			return na < nb
		}
		return ba < bb
	}
	if a.Scene != b.Scene {
		return a.Scene < b.Scene
	}
	return a.Take < b.Take
}

func atoiSafe(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return -1
		}
		n = n*10 + int(r-'0')
	}
	return n
}

func filterMissingSound(as []*model.Alignment) []*model.Alignment {
	var out []*model.Alignment
	for _, a := range as {
		if len(a.Sounds) == 0 {
			out = append(out, a)
		}
	}
	return out
}

// collectPickups gathers every pickup into one dedicated section,
// whether it was attached to an alignment or arrived as an orphan.
func collectPickups(as []*model.Alignment, orphanSound []*model.SoundRecord,
	orphanClip []*model.CameraClip) []model.PickupEntry {
	var out []model.PickupEntry
	for _, a := range as {
		if a.Pickup {
			out = append(out, model.PickupEntry{
				Kind:         "alignment",
				Alignment:    a,
				AlignmentRef: a.Scene + "/T" + itoa(a.Take),
				Reason:       "continuity row marked pickup/补拍",
			})
		}
		for _, snd := range a.Sounds {
			if snd.Pickup && !a.Pickup {
				out = append(out, model.PickupEntry{
					Kind:         "sound",
					Alignment:    a,
					Sound:        snd,
					AlignmentRef: a.Scene + "/T" + itoa(a.Take),
					SoundID:      snd.ID(),
					Reason:       "sound file flagged pickup while slate row is not",
				})
			}
		}
	}
	for _, snd := range orphanSound {
		if snd.Pickup {
			out = append(out, model.PickupEntry{
				Kind:    "sound",
				Sound:   snd,
				SoundID: snd.ID(),
				Reason:  "pickup sound file has no matching continuity row",
			})
		}
	}
	for _, c := range orphanClip {
		if c.Pickup {
			out = append(out, model.PickupEntry{
				Kind:   "clip",
				Clip:   c,
				ClipID: c.ID(),
				Reason: "pickup camera clip has no matching continuity row",
			})
		}
	}
	return out
}

func fillSummary(r *model.Report, slates []*model.SlateRow,
	sounds []*model.SoundRecord, clips []*model.CameraClip) {
	r.Summary = model.Summary{
		SlateRows:       len(slates),
		SoundRecords:    len(sounds),
		CameraClips:     len(clips),
		DuplicateGroups: len(r.DuplicateTakes),
		Pickups:         len(r.Pickups),
		MissingSound:    len(r.MissingSound),
		UnmatchedSound:  len(r.UnmatchedSound),
		UnmatchedCamera: len(r.UnmatchedCamera),
	}
	for _, a := range r.Alignments {
		switch a.Confidence {
		case model.ConfidenceHigh:
			r.Summary.HighConfidence++
		default:
			r.Summary.Review++
		}
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
