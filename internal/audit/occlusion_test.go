package audit

import (
	"math"
	"path/filepath"
	"sort"
	"testing"
)

func TestOcclusionMasksMatchGolden(t *testing.T) {
	g := loadGolden(t)
	base := filepath.Join("..", "..", "artifacts", "diagnostics", "SH030_CAM_A")

	for _, gf := range g.Frames {
		path := filepath.Join(base, maskFileName(gf.Frame))
		occ, err := AnalyzeOcclusion(gf.Frame, path, 0.02)
		if err != nil {
			t.Fatalf("frame %d: %v", gf.Frame, err)
		}
		if occ.Pixels != gf.Occlusion.Pixels {
			t.Errorf("frame %d pixels = %d, want %d", gf.Frame, occ.Pixels, gf.Occlusion.Pixels)
		}
		if math.Abs(occ.Fraction-gf.Occlusion.Fraction) > 1e-12 {
			t.Errorf("frame %d fraction = %.6f, want %.6f", gf.Frame, occ.Fraction, gf.Occlusion.Fraction)
		}
		if len(occ.Regions) != len(gf.Occlusion.Regions) {
			t.Fatalf("frame %d regions = %d, want %d", gf.Frame, len(occ.Regions), len(gf.Occlusion.Regions))
		}

		got := append([]Region(nil), occ.Regions...)
		sort.Slice(got, func(i, j int) bool { return got[i].Label < got[j].Label })
		wantRegions := append(gf.Occlusion.Regions[:0:0], gf.Occlusion.Regions...)
		sort.Slice(wantRegions, func(i, j int) bool { return wantRegions[i].Label < wantRegions[j].Label })

		for i, gr := range wantRegions {
			if got[i].Label != gr.Label {
				t.Errorf("frame %d region %d label = %q, want %q", gf.Frame, i, got[i].Label, gr.Label)
			}
			if got[i].X != gr.X || got[i].Y != gr.Y ||
				got[i].Width != gr.Width || got[i].Height != gr.Height ||
				got[i].Pixels != gr.Pixels {
				t.Errorf("frame %d region %d bbox = (%d,%d %dx%d) px=%d, want (%d,%d %dx%d) px=%d",
					gf.Frame, i, got[i].X, got[i].Y, got[i].Width, got[i].Height, got[i].Pixels,
					gr.X, gr.Y, gr.Width, gr.Height, gr.Pixels)
			}
		}
	}
}

func TestAnalyzeOcclusionMissingFile(t *testing.T) {
	if _, err := AnalyzeOcclusion(1, "does-not-exist.png", 0.02); err == nil {
		t.Fatal("expected error for missing mask file")
	}
}
