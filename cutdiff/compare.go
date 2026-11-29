package main

import (
	"fmt"
	"math"
	"sort"
)

const cutTolerance = 1.0 // 切点匹配容差(秒)

// compareGaps 对齐空洞 = 一方整段缺失(真实剪辑遗漏/多出)。
func compareGaps(rep *Report, ops []AlignOp, fps float64) {
	minGapFrames := int(fps * 0.5) // 至少 0.5 秒才上报
	if minGapFrames < 1 {
		minGapFrames = 1
	}
	pPos, mPos := 0, 0
	i := 0
	for i < len(ops) {
		op := ops[i]
		if op.Kind == 'M' {
			pPos++
			mPos++
			i++
			continue
		}
		kind := op.Kind
		startP, startM := pPos, mPos
		j := i
		for j < len(ops) && ops[j].Kind == kind {
			if kind == 'P' {
				pPos++
			} else {
				mPos++
			}
			j++
		}
		if j-i >= minGapFrames {
			var r TimeRange
			side := "母版缺失"
			if kind == 'F' {
				side = "审片版缺失"
				r = TimeRange{Start: float64(startM) / fps, End: float64(mPos) / fps}
			} else {
				r = TimeRange{Start: float64(startP) / fps, End: float64(pPos) / fps}
			}
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind:   "片段",
				Side:   side,
				Range:  &r,
				Detail: fmt.Sprintf("对齐后存在 %.1f 秒仅单侧拥有的画面", r.End-r.Start),
			})
		}
		i = j
	}
}

// compareCuts 双方各自检测切点, 映射到对方时间轴后配对。
func compareCuts(rep *Report, pFrames, mFrames []Frame, ops []AlignOp, fps, fallback float64) {
	pCuts := detectCuts(pFrames, fps)
	mCuts := detectCuts(mFrames, fps)
	rep.Stats["审片版切点数"] = len(pCuts)
	rep.Stats["母版切点数"] = len(mCuts)

	mappedP := make([]float64, len(pCuts))
	for i, t := range pCuts {
		mappedP[i] = mapTime(ops, fps, t, 'P', fallback)
	}
	// 按距离贪心配对, 避免近处切点被远处先抢走
	type cand struct {
		pi, mi int
		d      float64
	}
	var cands []cand
	for i, mt := range mappedP {
		for j, t := range mCuts {
			if d := math.Abs(t - mt); d <= cutTolerance {
				cands = append(cands, cand{i, j, d})
			}
		}
	}
	sort.Slice(cands, func(a, b int) bool { return cands[a].d < cands[b].d })
	usedP := make([]bool, len(pCuts))
	usedM := make([]bool, len(mCuts))
	for _, c := range cands {
		if usedP[c.pi] || usedM[c.mi] {
			continue
		}
		usedP[c.pi] = true
		usedM[c.mi] = true
	}
	for i := range pCuts {
		if !usedP[i] {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind:       "切点",
				Side:       "母版缺失",
				ProxyTime:  pCuts[i],
				MasterTime: mappedP[i],
				Detail:     "审片版切点在母版对应位置无匹配",
			})
		}
	}
	for j, t := range mCuts {
		if usedM[j] {
			continue
		}
		rep.Editorial = append(rep.Editorial, EditorialDiff{
			Kind:       "切点",
			Side:       "审片版缺失",
			ProxyTime:  mapTime(ops, fps, t, 'F', fallback),
			MasterTime: t,
			Detail:     "母版切点在审片版对应位置无匹配",
		})
	}
}

// compareVisual 共有帧逐帧差异, 基线以上持续异常才报(排除代理压缩噪声)。
func compareVisual(rep *Report, pFrames, mFrames []Frame, ops []AlignOp, fps float64) {
	type pair struct{ p, m int }
	var pairs []pair
	var diffs []float64
	for _, op := range ops {
		if op.Kind == 'M' {
			pairs = append(pairs, pair{op.P, op.M})
			diffs = append(diffs, frameMAD(&pFrames[op.P], &mFrames[op.M]))
		}
	}
	if len(diffs) == 0 {
		return
	}
	sorted := make([]float64, len(diffs))
	copy(sorted, diffs)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	thr := math.Max(median*4, 0.25)
	const minRun = 3 // 至少连续 3 帧
	runStart := -1
	flush := func(end int) {
		if runStart >= 0 && end-runStart >= minRun {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind: "画面",
				Side: "不一致",
				Range: &TimeRange{
					Start: float64(pairs[runStart].p) / fps,
					End:   float64(pairs[end-1].p) / fps,
				},
				Detail: fmt.Sprintf("共有内容画面持续差异超基线(%.2f vs 中位 %.2f)", thr, median),
			})
		}
		runStart = -1
	}
	for i, d := range diffs {
		if d > thr {
			if runStart < 0 {
				runStart = i
			}
		} else {
			flush(i)
		}
	}
	flush(len(diffs))
}

// compareAudio 声音事件 onset 配对, 时间经画面对齐锚点映射。
// suppressCutNearVisual 画面差异区/缺失片段边界处的"切点"多为该区域的起止帧, 合并去重。
func suppressCutNearVisual(rep *Report) {
	var visualRanges []TimeRange
	var gapRanges []TimeRange // 片段缺失区间(缺失方时间轴)
	for _, d := range rep.Editorial {
		if d.Kind == "画面" && d.Range != nil {
			visualRanges = append(visualRanges, *d.Range)
		}
		if d.Kind == "片段" && d.Range != nil {
			gapRanges = append(gapRanges, *d.Range)
		}
	}
	if len(visualRanges) == 0 && len(gapRanges) == 0 {
		return
	}
	kept := rep.Editorial[:0]
	dropped := 0
	for _, d := range rep.Editorial {
		if d.Kind == "切点" {
			near := false
			for _, r := range visualRanges {
				if d.ProxyTime >= r.Start-0.75 && d.ProxyTime <= r.End+0.75 {
					near = true
					break
				}
			}
			if !near {
				// 切点落在缺失片段区间(缺失方时间轴)内, 已被片段差异覆盖
				t := d.MasterTime
				if d.Side == "母版缺失" {
					t = d.ProxyTime
				}
				for _, r := range gapRanges {
					if t >= r.Start-0.75 && t <= r.End+0.75 {
						near = true
						break
					}
				}
			}
			if near {
				dropped++
				continue
			}
		}
		kept = append(kept, d)
	}
	rep.Editorial = kept
	if dropped > 0 {
		rep.Stats["合并到画面差异的切点数"] = dropped
	}
}

// compareAudio 声音事件 onset 配对, 时间经画面对齐锚点映射。
func compareAudio(rep *Report, pEnv, mEnv []float64, ops []AlignOp, fps, fallback float64) {
	pEv := detectOnsets(pEnv)
	mEv := detectOnsets(mEnv)
	usedM := make([]bool, len(mEv))
	for _, t := range pEv {
		mt := mapTime(ops, fps, t, 'P', fallback)
		best, bestD := -1, 0.6
		for j, u := range mEv {
			if usedM[j] {
				continue
			}
			if d := math.Abs(u - mt); d < bestD {
				best, bestD = j, d
			}
		}
		if best >= 0 {
			usedM[best] = true
		} else {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind: "声音", Side: "母版缺失", ProxyTime: t, MasterTime: mt,
				Detail: "审片版声音事件在母版无匹配",
			})
		}
	}
	for j, u := range mEv {
		if !usedM[j] {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind: "声音", Side: "审片版缺失", ProxyTime: mapTime(ops, fps, u, 'F', fallback), MasterTime: u,
				Detail: "母版声音事件在审片版无匹配",
			})
		}
	}
}

// compareSubs 字幕逐条文本+时间配对。
func compareSubs(rep *Report, proxyPath, masterPath, workDir string, pp, mp *ProbeInfo, ops []AlignOp, fps, fallback float64) error {
	if !pp.HasSubtitles() && !mp.HasSubtitles() {
		return nil
	}
	if pp.HasSubtitles() != mp.HasSubtitles() {
		side := "母版缺失"
		if mp.HasSubtitles() {
			side = "审片版缺失"
		}
		rep.Editorial = append(rep.Editorial, EditorialDiff{
			Kind: "字幕", Side: side, Detail: "仅一方包含字幕流",
		})
		return nil
	}
	pSRT, err := extractSubtitles(proxyPath, workDir, "proxy")
	if err != nil {
		return err
	}
	mSRT, err := extractSubtitles(masterPath, workDir, "master")
	if err != nil {
		return err
	}
	if pSRT == "" || mSRT == "" {
		return nil
	}
	pCues, err := parseSRT(pSRT)
	if err != nil {
		return err
	}
	mCues, err := parseSRT(mSRT)
	if err != nil {
		return err
	}
	rep.Stats["审片版字幕条数"] = len(pCues)
	rep.Stats["母版字幕条数"] = len(mCues)
	usedM := make([]bool, len(mCues))
	for _, c := range pCues {
		mt := mapTime(ops, fps, c.Start, 'P', fallback)
		best, bestD := -1, 1.0
		for j, mc := range mCues {
			if usedM[j] || normalizeText(mc.Text) != normalizeText(c.Text) {
				continue
			}
			if d := math.Abs(mc.Start - mt); d < bestD {
				best, bestD = j, d
			}
		}
		if best >= 0 {
			usedM[best] = true
		} else {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind: "字幕", Side: "母版缺失", ProxyTime: c.Start, MasterTime: mt,
				Detail: fmt.Sprintf("字幕无匹配: %q", c.Text),
			})
		}
	}
	for j, mc := range mCues {
		if !usedM[j] {
			rep.Editorial = append(rep.Editorial, EditorialDiff{
				Kind: "字幕", Side: "审片版缺失", ProxyTime: mapTime(ops, fps, mc.Start, 'F', fallback), MasterTime: mc.Start,
				Detail: fmt.Sprintf("字幕无匹配: %q", mc.Text),
			})
		}
	}
	return nil
}
