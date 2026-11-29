package main

import "fmt"

// matchKey 返回该引用类型用于对应关系的指纹：
// 音轨按声音指纹对应，字幕按画面哈希（时间轴）对应。
func matchKey(kind RefKind, t Take) string {
	if kind == RefAudio {
		return t.AudioFingerprint
	}
	return t.VideoHash
}

// Resolver 持有 take 版本、画面哈希与声音指纹的关系。
type Resolver struct {
	byID map[string]Take
	// byShot[shotID] 为该镜头全部 take（任意版本）。
	byShot map[string][]Take
}

func NewResolver(takes []Take) (*Resolver, error) {
	r := &Resolver{byID: map[string]Take{}, byShot: map[string][]Take{}}
	for _, t := range takes {
		if t.ID == "" || t.ShotID == "" {
			return nil, fmt.Errorf("take 缺少 id 或 shot_id: %+v", t)
		}
		if _, dup := r.byID[t.ID]; dup {
			return nil, fmt.Errorf("take id 重复: %s", t.ID)
		}
		r.byID[t.ID] = t
		r.byShot[t.ShotID] = append(r.byShot[t.ShotID], t)
	}
	return r, nil
}

// inSupersedeChain 报告 candidate 是否位于 old 的显式替换链上。
// old 无显式链时视为不限制。
func (r *Resolver) inSupersedeChain(old, candidate Take) bool {
	if old.SupersededBy == "" {
		return true
	}
	seen := map[string]bool{old.ID: true}
	cur := old
	for cur.SupersededBy != "" {
		next, ok := r.byID[cur.SupersededBy]
		if !ok || seen[next.ID] {
			return false // 链断裂或成环
		}
		if next.ID == candidate.ID {
			return true
		}
		seen[next.ID] = true
		cur = next
	}
	return false
}

// Resolve 解析全部引用，只替换明确对应的引用。
func (r *Resolver) Resolve(refs []Reference) Report {
	rep := Report{}
	for _, ref := range refs {
		res := r.resolveOne(ref)
		rep.Resolutions = append(rep.Resolutions, res)
		if res.Status == StatusBroken {
			rep.BrokenLinks = append(rep.BrokenLinks, res)
		}
		if res.Status == StatusReplaced {
			ref.TakeID = res.NewTakeID
		}
		rep.References = append(rep.References, ref)
	}
	return rep
}

func (r *Resolver) resolveOne(ref Reference) Resolution {
	res := Resolution{ReferenceID: ref.ID, Kind: ref.Kind, OldTakeID: ref.TakeID}

	old, ok := r.byID[ref.TakeID]
	if !ok {
		res.Status = StatusBroken
		res.Reason = "引用的旧 take 缺失，保留断链记录"
		return res
	}

	// 候选：同镜头、更高版本、指纹/哈希一致、且在显式替换链上（若声明）。
	key := matchKey(ref.Kind, old)
	var cands []Take
	for _, t := range r.byShot[old.ShotID] {
		if t.Version <= old.Version {
			continue
		}
		if matchKey(ref.Kind, t) != key {
			continue
		}
		if !r.inSupersedeChain(old, t) {
			continue
		}
		cands = append(cands, t)
	}

	hasNewer := false
	for _, t := range r.byShot[old.ShotID] {
		if t.Version > old.Version {
			hasNewer = true
			break
		}
	}

	switch {
	case !hasNewer:
		res.Status = StatusKept
		res.Reason = "引用已指向最新版本"
	case len(cands) == 1:
		res.Status = StatusReplaced
		res.NewTakeID = cands[0].ID
		res.Reason = fmt.Sprintf("唯一对应新版本 %s（v%d）", cands[0].ID, cands[0].Version)
	case len(cands) == 0:
		res.Status = StatusBroken
		res.Reason = "存在新版本但指纹/哈希均不对应，保留断链记录"
	default:
		res.Status = StatusAmbiguous
		ids := make([]string, 0, len(cands))
		for _, c := range cands {
			ids = append(ids, c.ID)
		}
		res.Candidates = ids
		res.Reason = "多个候选均对应，无法唯一确定，保留原引用"
	}
	return res
}
