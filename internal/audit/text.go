package audit

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteText renders the human-readable Chinese audit report.
func WriteText(path string, r *Report) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var b strings.Builder

	fmt.Fprintf(&b, "镜头 %s\n", r.Shot.ID)
	fmt.Fprintf(&b, "平板: %.0f fps / %.0f deg = %f ms (%d 帧)\n",
		r.Timing.PlateFPS, r.Timing.PlateShutterDeg, r.Timing.PlateExposureSec*1000, r.Summary.FramesAnalyzed)
	fmt.Fprintf(&b, "目标: %.0f fps / %.0f deg = %f ms\n",
		r.Timing.TargetFPS, r.Timing.TargetShutterDeg, r.Timing.TargetExposureSec*1000)
	fmt.Fprintf(&b, "CG: %.0f fps 点采样\n", r.Timing.CGFPS)
	fmt.Fprintf(&b, "回套: %.0f fps / %.0f deg = %f ms\n",
		r.Timing.ConformFPS, r.Timing.ConformShutterDeg, r.Timing.ConformExposureSec*1000)
	fmt.Fprintf(&b, "曝光倍率: %.4f x (1.0 为目标；>1 表示过强)\n", r.Timing.OvershutterFactor)
	fmt.Fprintf(&b, "帧率换算: %s\n", r.Timing.FrameRateNote)
	fmt.Fprintf(&b, "结论: %s\n\n", r.Summary.Verdict)

	b.WriteString("图像对比: 工作区未提供 plate/CG/conform 像素序列，MAE/锐度/模糊比无法重算；\n")
	b.WriteString("          以下数值结论仅基于快门核几何与遮挡掩码独立重建。参考报告 example-report.*\n")
	b.WriteString("          含完整图像指标，可在原始序列恢复后用本工具的同一快门核复算。\n\n")

	b.WriteString("逐帧曝光与权重:\n")
	for _, fr := range r.Frames {
		k := fr.Kernel
		fmt.Fprintf(&b, "  f%d  [%.6f, %.6f]s  coverage %.1f%%  recon=%d samples\n",
			fr.Frame, k.Target.Start, k.Target.End, k.CoverageFraction*100, len(k.Samples))
		shown := 6
		if len(k.Samples) < shown {
			shown = len(k.Samples)
		}
		for _, s := range k.Samples[:shown] {
			fmt.Fprintf(&b, "       %d @ %.6fs w=%.4f\n", s.Frame, s.CenterSeconds, s.Weight)
		}
		if len(k.Samples) > shown {
			fmt.Fprintf(&b, "       ... %d more samples\n", len(k.Samples)-shown)
		}
		writeOcclusionText(&b, fr.Occlusion)
	}

	occ := r.Summary.UnrecoverableOcclusion
	fmt.Fprintf(&b, "\n无法恢复的遮挡: %d/%d 帧受影响，累计 %d pixel-frames，最大 %.2f%%/帧\n",
		occ.FramesAffected, occ.TotalFrames, occ.TotalPixelFrames, occ.MaxFraction*100)
	fmt.Fprintf(&b, "涉及区域: %s\n", strings.Join(occ.Labels, ", "))
	b.WriteString("注: 掩码为二值图，区域几何/标签可独立恢复；逐像素 mean_bad_weight 是模拟器按时间\n")
	b.WriteString("    支撑缺失比例计算的（rig 阴影恒为 1.0；前景扫过为被遮列占比），无法从掩码反推，\n")
	b.WriteString("    需原始多相位 CG 与深度/遮挡通道才能复算。\n\n")

	b.WriteString("处理建议:\n")
	for _, a := range r.Summary.Actions {
		fmt.Fprintf(&b, "  - %s\n", a)
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func writeOcclusionText(b *strings.Builder, o Occlusion) {
	if o.Pixels == 0 {
		return
	}
	fmt.Fprintf(b, "       遮挡不可恢复: %d px (%.2f%%), %d 个区域\n",
		o.Pixels, o.Fraction*100, len(o.Regions))
	for _, reg := range o.Regions {
		fmt.Fprintf(b, "         %s bbox=(%d,%d %dx%d) %d px\n",
			reg.Label, reg.X, reg.Y, reg.Width, reg.Height, reg.Pixels)
	}
}
