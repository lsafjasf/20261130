package align

import (
	"sort"

	"slatematch/internal/model"
	"slatematch/internal/parse"
)

// BuildIdentities materializes the three identity layers independently
// of the alignment verdict:
//
//	layer 1 scene: canonical scene id plus every raw label each source
//	                used for it (proves the label reconciliation);
//	layer 2 take:  slate take numbering linked to sound-file take
//	                labels by shared scene/take code;
//	layer 3 shot:  camera shot ids, their clips (multi-camera), and
//	                any scene/take tag linking them upward.
func BuildIdentities(
	slates []*model.SlateRow,
	sounds []*model.SoundRecord,
	clips []*model.CameraClip,
) model.Identities {
	return model.Identities{
		Scenes: buildScenes(slates, sounds, clips),
		Takes:  buildTakes(slates, sounds),
		Shots:  buildShots(clips),
	}
}

type sceneAgg struct {
	canonical string
	labels    map[model.SourceLabel]bool
	suffix    bool
}

func buildScenes(
	slates []*model.SlateRow,
	sounds []*model.SoundRecord,
	clips []*model.CameraClip,
) []*model.SceneIdentity {
	aggs := map[string]*sceneAgg{}
	add := func(canonical, raw, source string) {
		ag := aggs[canonical]
		if ag == nil {
			ag = &sceneAgg{canonical: canonical, labels: map[model.SourceLabel]bool{}}
			aggs[canonical] = ag
		}
		ag.labels[model.SourceLabel{Source: source, Label: raw}] = true
		if canonical != parse.SceneBase(canonical) {
			ag.suffix = true
		}
	}
	for _, s := range slates {
		add(s.Scene, s.RawScene, "slate")
	}
	for _, snd := range sounds {
		raw := snd.RawScene
		if raw == "" {
			raw = snd.Scene
		}
		add(snd.Scene, raw, "sound")
	}
	for _, c := range clips {
		if c.Scene == "" {
			continue
		}
		raw := c.RawScene
		if raw == "" {
			raw = c.Scene
		}
		add(c.Scene, raw, "camera")
	}
	out := make([]*model.SceneIdentity, 0, len(aggs))
	for _, ag := range aggs {
		labels := make([]model.SourceLabel, 0, len(ag.labels))
		for l := range ag.labels {
			labels = append(labels, l)
		}
		sort.Slice(labels, func(i, j int) bool {
			if labels[i].Source != labels[j].Source {
				return labels[i].Source < labels[j].Source
			}
			return labels[i].Label < labels[j].Label
		})
		out = append(out, &model.SceneIdentity{
			Canonical: ag.canonical,
			Base:      parse.SceneBase(ag.canonical),
			Labels:    labels,
			HasSuffix: ag.suffix,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return lessTake(takeKey{out[i].Canonical, 0}, takeKey{out[j].Canonical, 0})
	})
	return out
}

func buildTakes(slates []*model.SlateRow,
	sounds []*model.SoundRecord) []*model.TakeIdentity {
	aggs := map[takeKey]*model.TakeIdentity{}
	get := func(k takeKey) *model.TakeIdentity {
		t := aggs[k]
		if t == nil {
			t = &model.TakeIdentity{Scene: k.Scene, Take: k.Take, Kind: "regular"}
			aggs[k] = t
		}
		return t
	}
	for _, s := range slates {
		t := get(takeKey{s.Scene, s.Take})
		t.SlateIDs = append(t.SlateIDs, s.ID())
		if s.Pickup {
			t.Kind = "pickup"
		}
	}
	for _, snd := range sounds {
		t := get(takeKey{snd.Scene, snd.Take})
		t.SoundFiles = append(t.SoundFiles, snd.ID())
		if snd.Pickup {
			t.Kind = "pickup"
		}
	}
	keys := make([]takeKey, 0, len(aggs))
	for k := range aggs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return lessTake(keys[i], keys[j]) })
	out := make([]*model.TakeIdentity, 0, len(keys))
	for _, k := range keys {
		t := aggs[k]
		sort.Strings(t.SlateIDs)
		sort.Strings(t.SoundFiles)
		out = append(out, t)
	}
	return out
}

func buildShots(clips []*model.CameraClip) []*model.ShotIdentity {
	aggs := map[string]*model.ShotIdentity{}
	for _, c := range clips {
		sh := aggs[c.Shot]
		if sh == nil {
			sh = &model.ShotIdentity{Shot: c.Shot, Camera: c.Camera}
			aggs[c.Shot] = sh
		}
		sh.Clips = append(sh.Clips, c.ID())
		if c.HasTake && c.Scene != "" {
			sh.HasTag = true
			sh.LinkedScene = c.Scene
			sh.LinkedTake = c.Take
		}
		if sh.Camera == "" {
			sh.Camera = c.Camera
		}
	}
	out := make([]*model.ShotIdentity, 0, len(aggs))
	for _, sh := range aggs {
		sort.Strings(sh.Clips)
		out = append(out, sh)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Shot < out[j].Shot })
	return out
}
