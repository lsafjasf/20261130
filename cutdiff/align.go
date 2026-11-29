package main

// AlignOp 描述两版时间线的对应关系。
type AlignOp struct {
	Kind byte // 'M' 共有帧, 'P' 仅审片版, 'F' 仅母版
	P, M int  // 帧序号(未使用时为 -1)
}

// alignFrames 带状 Needleman-Wunsch: 以 dHash 相似度对齐两列分析帧,
// 天然支持一方多/少镜头(插删段), hint 为音频互相关给的初始偏移。
func alignFrames(proxy, master []Frame, hint int) []AlignOp {
	n, m := len(proxy), len(master)
	band := 40 // 分析帧带宽; 围绕 hint 扩展
	if n < band*2 || m < band*2 {
		band = max(n, m) + 1 // 短片直接全矩阵
	}
	const negInf = -1 << 30
	// 打分: dHash 差异大直接判负; 否则按归一化像素 MAD 给分,
	// 同内容帧(含局部画面修改)得分高于 gap, 异镜头得分低于 gap。
	match := func(i, j int) int {
		if hamming(proxy[i].Hash, master[j].Hash) > 16 {
			return -20
		}
		mad := frameMAD(&proxy[i], &master[j])
		return int((0.6 - mad) * 20)
	}
	const gap = -6
	// dp 用滚动行, 列为 j-(i+hint) 的带状下标
	width := 2*band + 1
	idx := func(i, j int) (int, bool) {
		k := j - (i + hint) + band
		if k < 0 || k >= width {
			return 0, false
		}
		return k, true
	}
	prev := make([]int, width)
	curr := make([]int, width)
	type move struct{ from byte } // 'D' 对角 'U' 上(proxy gap) 'L' 左(master gap)
	trace := make([][]byte, n+1)
	for i := range trace {
		trace[i] = make([]byte, width)
	}
	for k := 1; k < width; k++ {
		prev[k] = negInf
	}
	for i := 0; i <= n; i++ {
		for k := 0; k < width; k++ {
			curr[k] = negInf
		}
		for j := max(0, i+hint-band); j <= min(m, i+hint+band); j++ {
			k, ok := idx(i, j)
			if !ok {
				continue
			}
			if i == 0 && j == 0 {
				curr[k] = 0
				continue
			}
			best := negInf
			var from byte
			if i > 0 && j > 0 {
				if pk, ok := idx(i-1, j-1); ok && prev[pk] != negInf {
					if v := prev[pk] + match(i-1, j-1); v > best {
						best, from = v, 'D'
					}
				}
			}
			if i > 0 { // proxy 帧 i-1 无对应(仅审片版)
				if pk, ok := idx(i-1, j); ok && prev[pk] != negInf {
					if v := prev[pk] + gap; v > best {
						best, from = v, 'U'
					}
				}
			}
			if j > 0 { // master 帧 j-1 无对应(仅母版)
				if lk, ok := idx(i, j-1); ok && curr[lk] != negInf {
					if v := curr[lk] + gap; v > best {
						best, from = v, 'L'
					}
				}
			}
			curr[k] = best
			trace[i][k] = from
		}
		prev, curr = curr, prev
	}
	// 回溯
	var ops []AlignOp
	i, j := n, m
	for i > 0 || j > 0 {
		k, _ := idx(i, j)
		switch trace[i][k] {
		case 'D':
			ops = append(ops, AlignOp{Kind: 'M', P: i - 1, M: j - 1})
			i--
			j--
		case 'U':
			ops = append(ops, AlignOp{Kind: 'P', P: i - 1, M: -1})
			i--
		default:
			ops = append(ops, AlignOp{Kind: 'F', P: -1, M: j - 1})
			j--
		}
	}
	for l, r := 0, len(ops)-1; l < r; l, r = l+1, r-1 {
		ops[l], ops[r] = ops[r], ops[l]
	}
	return ops
}

// mapTime 把 src 侧时间映射到 dst 侧: 基于最近的对齐锚点做分段线性映射。
// side='P' 表示从审片版映射到母版, 'F' 反之。无锚点时回退到全局偏移。
func mapTime(ops []AlignOp, fps float64, t float64, side byte, fallbackOffset float64) float64 {
	frame := int(t * fps)
	bestDist := -1
	bestDelta := fallbackOffset
	for _, op := range ops {
		if op.Kind != 'M' {
			continue
		}
		var src int
		var delta float64
		if side == 'P' {
			src = op.P
			delta = float64(op.M-op.P) / fps
		} else {
			src = op.M
			delta = float64(op.P-op.M) / fps
		}
		d := src - frame
		if d < 0 {
			d = -d
		}
		if bestDist < 0 || d < bestDist {
			bestDist, bestDelta = d, delta
		}
	}
	return t + bestDelta
}
