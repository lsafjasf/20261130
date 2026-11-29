package main

import (
	"fmt"
	"math"
	"os"
)

func run(proxyPath, masterPath, workDir string, analyzeFPS float64) (*Report, error) {
	rep := &Report{
		ProxyPath:  proxyPath,
		MasterPath: masterPath,
		Ref: RefSpec{
			FPS:        analyzeFPS,
			FrameSize:  fmt.Sprintf("%dx%d gray", refFrameW, refFrameH),
			Color:      "灰度+均值方差归一(消除色彩/增益差)",
			SampleRate: refSampleRate,
			TargetLUFS: refLUFS,
		},
		Stats: map[string]int{},
	}

	// 1. 探测两版技术参数
	pp, err := probe(proxyPath)
	if err != nil {
		return nil, err
	}
	mp, err := probe(masterPath)
	if err != nil {
		return nil, err
	}
	if pp.Video() == nil || mp.Video() == nil {
		return nil, fmt.Errorf("输入缺少视频流")
	}
	recordProxyDiffs(rep, pp, mp)

	// 2. 建立公共参考: 统一帧率/尺寸/灰度画面 + 统一响度音频
	pGray, err := normalizeVideo(proxyPath, workDir, "proxy", analyzeFPS)
	if err != nil {
		return nil, err
	}
	mGray, err := normalizeVideo(masterPath, workDir, "master", analyzeFPS)
	if err != nil {
		return nil, err
	}
	pGain, mGain := 0.0, 0.0
	if pp.Audio() != nil && mp.Audio() != nil {
		pl, err1 := measureLoudness(proxyPath)
		ml, err2 := measureLoudness(masterPath)
		if err1 == nil && err2 == nil {
			pGain, mGain = refLUFS-pl, refLUFS-ml
			if math.Abs(pl-ml) > 0.5 {
				rep.ProxyDiffs = append(rep.ProxyDiffs, ProxyDiff{
					Aspect:   "音频增益",
					Proxy:    fmt.Sprintf("%.1f LUFS", pl),
					Master:   fmt.Sprintf("%.1f LUFS", ml),
					Handling: fmt.Sprintf("分别补偿 %+.1f / %+.1f dB 至 %.0f LUFS", pGain, mGain, refLUFS),
				})
			}
		}
	}

	// 3. 音频归一 + 包络, 互相关给对齐初始偏移
	fallbackOffset := 0.0
	alignScore := 0.0
	var pEnv, mEnv []float64
	hasAudio := pp.Audio() != nil && mp.Audio() != nil
	if hasAudio {
		pPCM, err := normalizeAudio(proxyPath, workDir, "proxy", pGain)
		if err != nil {
			return nil, err
		}
		mPCM, err := normalizeAudio(masterPath, workDir, "master", mGain)
		if err != nil {
			return nil, err
		}
		ps, _ := loadPCM(pPCM)
		ms, _ := loadPCM(mPCM)
		pEnv, mEnv = envelope(ps), envelope(ms)
		// 在包络一阶差分上做互相关, 让 onset 主导而非持续电平
		off, score := xcorrOffset(diffEnv(pEnv), diffEnv(mEnv))
		fallbackOffset = -float64(off) / envRate // proxy时间 + offset ≈ master时间
		alignScore = score
		rep.Stats["proxy音频事件数"] = len(detectOnsets(pEnv))
		rep.Stats["master音频事件数"] = len(detectOnsets(mEnv))
	}
	rep.AlignScore = alignScore

	// 4. 画面帧序列对齐(支持插删段)
	pFrames, err := loadFrames(pGray)
	if err != nil {
		return nil, err
	}
	mFrames, err := loadFrames(mGray)
	if err != nil {
		return nil, err
	}
	hint := int(math.Round(-fallbackOffset * analyzeFPS))
	ops := alignFrames(pFrames, mFrames, hint)
	if os.Getenv("CUTDIFF_DEBUG") != "" {
		debugPairs(pFrames, mFrames)
	}
	rep.Stats["对齐共有帧"] = countOps(ops, 'M')
	rep.Stats["仅审片版帧"] = countOps(ops, 'P')
	rep.Stats["仅母版帧"] = countOps(ops, 'F')

	// 5. 四类比较
	compareGaps(rep, ops, analyzeFPS)
	compareCuts(rep, pFrames, mFrames, ops, analyzeFPS, fallbackOffset)
	compareVisual(rep, pFrames, mFrames, ops, analyzeFPS)
	if hasAudio {
		compareAudio(rep, pEnv, mEnv, ops, analyzeFPS, fallbackOffset)
	}
	if err := compareSubs(rep, proxyPath, masterPath, workDir, pp, mp, ops, analyzeFPS, fallbackOffset); err != nil {
		return nil, err
	}
	suppressCutNearVisual(rep)
	return rep, nil
}

func diffEnv(env []float64) []float64 {
	if len(env) < 2 {
		return env
	}
	d := make([]float64, len(env)-1)
	for i := range d {
		if v := env[i+1] - env[i]; v > 0 {
			d[i] = v
		}
	}
	return d
}

// debugPairs 打印若干帧对的 MAD/汉明距离, 用于调对齐打分。
func debugPairs(p, m []Frame) {
	fmt.Println("  [debug] 帧对样本 (p帧 m帧 mad hamming):")
	for _, pf := range []int{4, 12, 20, 26, 30} {
		if pf >= len(p) {
			continue
		}
		for _, mf := range []int{4, 12, 20, 26, 30, 36, 42} {
			if mf >= len(m) {
				continue
			}
			fmt.Printf("    p%-3d m%-3d mad=%.2f ham=%d\n", pf, mf,
				frameMAD(&p[pf], &m[mf]), hamming(p[pf].Hash, m[mf].Hash))
		}
	}
}

func countOps(ops []AlignOp, kind byte) int {
	c := 0
	for _, op := range ops {
		if op.Kind == kind {
			c++
		}
	}
	return c
}

func recordProxyDiffs(rep *Report, pp, mp *ProbeInfo) {
	pv, mv := pp.Video(), mp.Video()
	if fmt.Sprintf("%.3f", pv.FPS()) != fmt.Sprintf("%.3f", mv.FPS()) {
		rep.ProxyDiffs = append(rep.ProxyDiffs, ProxyDiff{
			Aspect:   "帧率",
			Proxy:    fmt.Sprintf("%.3f fps", pv.FPS()),
			Master:   fmt.Sprintf("%.3f fps", mv.FPS()),
			Handling: "统一重采样至分析帧率",
		})
	}
	if pv.Width != mv.Width || pv.Height != mv.Height {
		rep.ProxyDiffs = append(rep.ProxyDiffs, ProxyDiff{
			Aspect:   "分辨率",
			Proxy:    fmt.Sprintf("%dx%d", pv.Width, pv.Height),
			Master:   fmt.Sprintf("%dx%d", mv.Width, mv.Height),
			Handling: "统一缩放至分析帧尺寸",
		})
	}
	pColor := fmt.Sprintf("%s/%s/%s", pv.ColorSpace, pv.ColorTransfer, pv.ColorPrimaries)
	mColor := fmt.Sprintf("%s/%s/%s", mv.ColorSpace, mv.ColorTransfer, mv.ColorPrimaries)
	if pColor != mColor || pv.PixFmt != mv.PixFmt {
		rep.ProxyDiffs = append(rep.ProxyDiffs, ProxyDiff{
			Aspect:   "色彩",
			Proxy:    pColor + " " + pv.PixFmt,
			Master:   mColor + " " + mv.PixFmt,
			Handling: "转灰度并做均值方差归一",
		})
	}
}
