package main

import (
	"fmt"
	"math"
	"os"
	"sort"
)

const frameBytes = refFrameW * refFrameH

// Frame 是归一化后的分析帧: 灰度已做均值/方差归一, 消除色彩与增益差异。
type Frame struct {
	Pix  []float64 // 归一化像素
	Hash uint64    // 8x8 dHash, 对亮度/对比度不敏感
	Hist [16]int   // 灰度直方图(切点检测用)
}

func loadFrames(path string) ([]Frame, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	n := len(raw) / frameBytes
	if n == 0 {
		return nil, fmt.Errorf("%s 无有效帧", path)
	}
	frames := make([]Frame, n)
	for i := 0; i < n; i++ {
		frames[i] = makeFrame(raw[i*frameBytes : (i+1)*frameBytes])
	}
	return frames, nil
}

func makeFrame(raw []byte) Frame {
	f := Frame{Pix: make([]float64, len(raw))}
	var sum, sq float64
	for _, b := range raw {
		v := float64(b)
		sum += v
		sq += v * v
		f.Hist[b>>4]++
	}
	mean := sum / float64(len(raw))
	std := math.Sqrt(sq/float64(len(raw)) - mean*mean)
	if std < 1 {
		std = 1
	}
	for i, b := range raw {
		f.Pix[i] = (float64(b) - mean) / std
	}
	f.Hash = dhash(raw)
	return f
}

// dhash 基于相邻像素梯度, 对整体亮度/增益变化稳健。
func dhash(raw []byte) uint64 {
	var h uint64
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			a := raw[y*refFrameH/8*refFrameW+x*refFrameW/8]
			b := raw[y*refFrameH/8*refFrameW+(x+1)*refFrameW/8]
			if a > b {
				h |= 1 << (y*8 + x)
			}
		}
	}
	return h
}

func hamming(a, b uint64) int {
	d := a ^ b
	c := 0
	for d != 0 {
		c += int(d & 1)
		d >>= 1
	}
	return c
}

// histDist 直方图卡方距离, 用于切点检测。
func histDist(a, b *Frame) float64 {
	var d float64
	for i := 0; i < 16; i++ {
		den := float64(a.Hist[i] + b.Hist[i])
		if den > 0 {
			diff := float64(a.Hist[i] - b.Hist[i])
			d += diff * diff / den
		}
	}
	return d
}

// frameMAD 归一化像素平均绝对差, 用于画面变化比较。
func frameMAD(a, b *Frame) float64 {
	var s float64
	for i := range a.Pix {
		s += math.Abs(a.Pix[i] - b.Pix[i])
	}
	return s / float64(len(a.Pix))
}

// detectCuts 自适应阈值切点检测, 返回切点时间(秒)。
func detectCuts(frames []Frame, fps float64) []float64 {
	if len(frames) < 3 {
		return nil
	}
	dists := make([]float64, len(frames)-1)
	var sum float64
	for i := range dists {
		dists[i] = histDist(&frames[i], &frames[i+1])
		sum += dists[i]
	}
	mean := sum / float64(len(dists))
	var sq float64
	for _, d := range dists {
		sq += (d - mean) * (d - mean)
	}
	sorted := make([]float64, len(dists))
	copy(sorted, dists)
	sort.Float64s(sorted)
	median := sorted[len(sorted)/2]
	// 稳健阈值: 切点是极少数帧, 用中位数倍数避免被大值拉爆
	thr := median * 8
	if thr < 25 {
		thr = 25
	}
	std := math.Sqrt(sq / float64(len(dists)))
	if os.Getenv("CUTDIFF_DEBUG") != "" {
		top := sorted
		if len(top) > 8 {
			top = top[len(top)-8:]
		}
		fmt.Printf("  [debug] 切点距离 top=%v 阈值=%.1f (mean=%.1f std=%.1f)\n",
			roundSlice(top), thr, mean, std)
	}
	var cuts []float64
	for i, d := range dists {
		if d > thr {
			cuts = append(cuts, float64(i+1)/fps)
		}
	}
	// 合并 1 秒内的相邻检出(同一过渡被重采样拖尾拆成多次)
	merged := cuts[:0]
	for _, c := range cuts {
		if n := len(merged); n > 0 && c-merged[n-1] <= 1.0 {
			continue
		}
		merged = append(merged, c)
	}
	if os.Getenv("CUTDIFF_DEBUG") != "" {
		fmt.Printf("  [debug] 切点=%v 阈值=%.1f\n", roundSlice(merged), thr)
	}
	return merged
}

func roundSlice(x []float64) []float64 {
	out := make([]float64, len(x))
	for i, v := range x {
		out[i] = math.Round(v*10) / 10
	}
	return out
}
