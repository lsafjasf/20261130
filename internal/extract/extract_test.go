package extract

import (
	"image"
	stdcolor "image/color"
	"path/filepath"
	"testing"

	"shadetrack/internal/color"
)

func synthFrame(lin color.RGB, w, h int) *image.RGBA {
	enc := func(v float64) uint8 {
		e := color.LinearToSRGB(v)
		return uint8(min(255, max(0, e*255+0.5)))
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	c := stdcolor.RGBA{enc(lin.R), enc(lin.G), enc(lin.B), 255}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestExtractFromFrame(t *testing.T) {
	dir := t.TempDir()
	gray := color.RGB{R: 0.4, G: 0.4, B: 0.4}
	img := synthFrame(gray, 24, 18)
	framePath := filepath.Join(dir, "f0.png")
	if err := WritePNG(framePath, img); err != nil {
		t.Fatal(err)
	}
	manifest := &Manifest{
		Cameras: []string{"cam0"},
		Frames: []FrameInput{{
			Time: 10, Path: "f0.png", Space: "srgb",
			ROIs: []ROI{{
				Kind: "gray", AnchorID: "card1", Camera: "cam0",
				X0: 2, Y0: 2, X1: 22, Y1: 16,
			}},
		}},
	}
	got, err := Run(manifest, dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Observations) != 1 {
		t.Fatalf("expected one observation, got %d", len(got.Observations))
	}
	o := got.Observations[0]
	if o.NPixels != 20*14 {
		t.Fatalf("pixel count wrong: %d", o.NPixels)
	}
	// synthFrame encoded linear 0.4 to sRGB; extract must decode it back.
	want := 0.4
	if d := abs(o.R - want); d > 0.01 {
		t.Fatalf("linearized mean wrong: %.6f vs %.6f", o.R, want)
	}
	if got.Space != "linear" {
		t.Fatal("output space must be linear")
	}
}

func TestLoadManifestMissing(t *testing.T) {
	if _, err := LoadManifest(filepath.Join(t.TempDir(), "nope.json")); err == nil {
		t.Fatal("expected error for missing manifest")
	}
}

func abs(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
