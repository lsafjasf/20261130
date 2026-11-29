// Package align builds the three-layer identity relations and aligns
// continuity slates, sound files and camera clips.
//
// Identity is always derived from numbering (scene/take labels and
// camera shot ids). Timestamps are corroborating evidence only: a
// timestamp mismatch can downgrade an alignment to "review", but can
// never move a record onto another slate or overwrite a code match.
package align

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"slatematch/internal/model"
)

type takeKey struct {
	Scene string
	Take  int
}

// Engine holds configuration and index state for one alignment run.
type Engine struct {
	Tolerance time.Duration
}

func NewEngine(tolerance time.Duration) *Engine {
	return &Engine{Tolerance: tolerance}
}

type indexed struct {
	slates     []*model.SlateRow
	sounds     []*model.SoundRecord
	clips      []*model.CameraClip
	slateByKey map[takeKey][]*model.SlateRow
	soundByKey map[takeKey][]*model.SoundRecord
	clipByTag  map[takeKey][]*model.CameraClip
	clipByShot map[string][]*model.CameraClip
	usedSound  map[string]bool
	usedClip   map[string]bool
	duplicates []model.DuplicateGroup
}

func (e *Engine) index(
	slates []*model.SlateRow,
	sounds []*model.SoundRecord,
	clips []*model.CameraClip,
) *indexed {
	idx := &indexed{
		slates:     slates,
		sounds:     sounds,
		clips:      clips,
		slateByKey: map[takeKey][]*model.SlateRow{},
		soundByKey: map[takeKey][]*model.SoundRecord{},
		clipByTag:  map[takeKey][]*model.CameraClip{},
		clipByShot: map[string][]*model.CameraClip{},
		usedSound:  map[string]bool{},
		usedClip:   map[string]bool{},
	}
	slateSeen := map[takeKey][]string{}
	for _, s := range slates {
		k := takeKey{s.Scene, s.Take}
		slateSeen[k] = append(slateSeen[k], s.ID())
		idx.slateByKey[k] = append(idx.slateByKey[k], s)
	}
	for k, ids := range slateSeen {
		if len(ids) > 1 {
			idx.duplicates = append(idx.duplicates, model.DuplicateGroup{
				Source: "slate", Scene: k.Scene, Take: k.Take,
				Records: ids, Reason: "multiple continuity rows share the same scene/take",
			})
		}
	}
	for _, snd := range sounds {
		k := takeKey{snd.Scene, snd.Take}
		idx.soundByKey[k] = append(idx.soundByKey[k], snd)
	}
	for k, group := range idx.soundByKey {
		if len(group) > 1 {
			ids := make([]string, 0, len(group))
			for _, g := range group {
				ids = append(ids, g.ID())
			}
			idx.duplicates = append(idx.duplicates, model.DuplicateGroup{
				Source: "sound", Scene: k.Scene, Take: k.Take,
				Records: ids, Reason: "multiple sound files carry the same scene/take label",
			})
		}
	}
	for _, c := range clips {
		idx.clipByShot[c.Shot] = append(idx.clipByShot[c.Shot], c)
		if c.Scene != "" && c.HasTake {
			k := takeKey{c.Scene, c.Take}
			idx.clipByTag[k] = append(idx.clipByTag[k], c)
		}
	}
	return idx
}

// Run aligns the three sources and returns the full report body.
func (e *Engine) Run(
	slates []*model.SlateRow,
	sounds []*model.SoundRecord,
	clips []*model.CameraClip,
) *model.Report {
	idx := e.index(slates, sounds, clips)
	keys := make([]takeKey, 0, len(idx.slateByKey))
	for k := range idx.slateByKey {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return lessTake(keys[i], keys[j]) })
	alignments := make([]*model.Alignment, 0, len(keys))
	for _, k := range keys {
		alignments = append(alignments, e.alignSlate(k, idx))
	}

	var unmatchedSound []*model.SoundRecord
	for _, snd := range sounds {
		if !idx.usedSound[snd.ID()] {
			unmatchedSound = append(unmatchedSound, snd)
		}
	}
	var unmatchedCamera []*model.CameraClip
	for _, c := range clips {
		if !idx.usedClip[c.ID()] {
			unmatchedCamera = append(unmatchedCamera, c)
		}
	}

	sort.SliceStable(idx.duplicates, func(i, j int) bool {
		a, b := idx.duplicates[i], idx.duplicates[j]
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return lessTake(takeKey{a.Scene, a.Take}, takeKey{b.Scene, b.Take})
	})

	report := &model.Report{
		TimeToleranceS:  int(e.Tolerance / time.Second),
		Identities:      BuildIdentities(slates, sounds, clips),
		Alignments:      alignments,
		DuplicateTakes:  idx.duplicates,
		Pickups:         collectPickups(alignments, unmatchedSound, unmatchedCamera),
		MissingSound:    filterMissingSound(alignments),
		UnmatchedSound:  unmatchedSound,
		UnmatchedCamera: unmatchedCamera,
	}
	fillSummary(report, slates, sounds, clips)
	return report
}

func (e *Engine) alignSlate(k takeKey, idx *indexed) *model.Alignment {
	slateGroup := idx.slateByKey[k]
	slate := slateGroup[0]
	a := &model.Alignment{
		Scene:  k.Scene,
		Take:   k.Take,
		Pickup: slate.Pickup,
		Slate:  slate,
		Issues: []model.Issue{},
	}
	for _, s := range slateGroup {
		a.SlateIDs = append(a.SlateIDs, s.ID())
		if s.Pickup {
			a.Pickup = true
		}
	}

	// Layer 2: sound take numbering, matched strictly by scene/take code.
	sndGroup := idx.soundByKey[k]
	for _, snd := range sndGroup {
		a.Sounds = append(a.Sounds, snd)
		a.SoundIDs = append(a.SoundIDs, snd.ID())
		idx.usedSound[snd.ID()] = true
	}
	switch len(sndGroup) {
	case 0:
		addIssue(a, "MISSING_SOUND",
			fmt.Sprintf("no sound file labeled scene %s take %d", slate.Scene, slate.Take))
	case 1:
		if sndGroup[0].Pickup && !slate.Pickup {
			addIssue(a, "PICKUP_FLAG_MISMATCH",
				sndGroup[0].ID()+" is flagged pickup but the slate row is not")
		}
	default:
		addIssue(a, "DUPLICATE_SOUND_TAKE",
			fmt.Sprintf("%d sound files share the label scene %s take %d",
				len(sndGroup), slate.Scene, slate.Take))
	}

	// Layer 3: camera clips, matched via shot id and/or scene/take tag.
	e.attachClips(slate, a, idx)

	// Timestamps corroborate but never override code-based identity.
	e.checkTimes(slateGroup, a)

	if len(slateGroup) > 1 {
		addIssue(a, "DUPLICATE_SLATE_TAKE",
			fmt.Sprintf("scene %s take %d appears on %d continuity rows: %s",
				k.Scene, k.Take, len(slateGroup), strings.Join(a.SlateIDs, ",")))
	}

	finalize(a)
	return a
}

func (e *Engine) attachClips(slate *model.SlateRow, a *model.Alignment, idx *indexed) {
	attached := map[string]*model.CameraClip{}
	for _, c := range idx.clipByTag[takeKey{slate.Scene, slate.Take}] {
		attached[c.ID()] = c
	}
	if slate.Shot != "" {
		for _, c := range idx.clipByShot[slate.Shot] {
			if _, ok := attached[c.ID()]; !ok {
				// Reached through the shot id. Its scene/take tag must
				// agree with the slate; otherwise the tag is suspect.
				if c.HasTake && (c.Scene != slate.Scene || c.Take != slate.Take) {
					addIssue(a, "SHOT_TAG_CONFLICT", fmt.Sprintf(
						"%s carries shot %s but is tagged scene %s take %d, conflicting with slate scene %s take %d",
						c.ID(), c.Shot, c.Scene, c.Take, slate.Scene, slate.Take))
				}
				if !c.HasTake {
					addIssue(a, "NO_SCENE_TAKE_TAG",
						c.ID()+" is linked only via shot id; no scene/take tag on the clip")
				}
				attached[c.ID()] = c
			}
		}
	}
	if len(attached) == 0 {
		addIssue(a, "MISSING_CAMERA",
			fmt.Sprintf("no camera clip linked to scene %s take %d", slate.Scene, slate.Take))
		return
	}
	shotSet := map[string]bool{}
	ids := make([]string, 0, len(attached))
	for id, c := range attached {
		ids = append(ids, id)
		shotSet[c.Shot] = true
		idx.usedClip[id] = true
		a.Clips = append(a.Clips, c)
		a.ClipIDs = append(a.ClipIDs, id)
	}
	sort.Strings(ids)
	for id := range shotSet {
		a.ShotIDs = append(a.ShotIDs, id)
	}
	sort.Strings(a.ShotIDs)
	if len(shotSet) > 1 {
		addIssue(a, "MULTIPLE_SHOT_IDS",
			fmt.Sprintf("clips %v resolve to more than one camera shot id", ids))
	}
}

func (e *Engine) checkTimes(slates []*model.SlateRow, a *model.Alignment) {
	for _, snd := range a.Sounds {
		if !snd.HasTime {
			continue
		}
		for _, slate := range slates {
			if !slate.HasTime {
				continue
			}
			if d := snd.At.Sub(slate.At); d > e.Tolerance || d < -e.Tolerance {
				addIssue(a, "TIME_MISMATCH", fmt.Sprintf(
					"%s timestamp is %s away from slate %s time (outside %s tolerance); code match retained for review",
					snd.ID(), d.Round(time.Second), slate.ID(), e.Tolerance))
			}
		}
	}
	for _, c := range a.Clips {
		if !c.HasTime {
			continue
		}
		for _, slate := range slates {
			if !slate.HasTime {
				continue
			}
			if d := c.At.Sub(slate.At); d > e.Tolerance || d < -e.Tolerance {
				addIssue(a, "TIME_MISMATCH", fmt.Sprintf(
					"%s timestamp is %s away from slate %s time (outside %s tolerance); code match retained for review",
					c.ID(), d.Round(time.Second), slate.ID(), e.Tolerance))
			}
		}
	}
}

func addIssue(a *model.Alignment, code, msg string) {
	for _, ex := range a.Issues {
		if ex.Code == code && ex.Message == msg {
			return
		}
	}
	a.Issues = append(a.Issues, model.Issue{Code: code, Message: msg})
}

func finalize(a *model.Alignment) {
	hasCode := func(code string) bool {
		for _, is := range a.Issues {
			if is.Code == code {
				return true
			}
		}
		return false
	}
	switch {
	case hasCode("DUPLICATE_SOUND_TAKE") || hasCode("DUPLICATE_SLATE_TAKE"):
		a.Status = model.StatusDuplicate
	case len(a.Sounds) == 0:
		a.Status = model.StatusMissingSound
	case len(a.Issues) > 0:
		a.Status = model.StatusReview
	default:
		a.Status = model.StatusAligned
	}
	if a.Status == model.StatusAligned && len(a.Sounds) == 1 && len(a.Clips) >= 1 {
		a.Confidence = model.ConfidenceHigh
	} else {
		a.Confidence = model.ConfidenceReview
	}
}
