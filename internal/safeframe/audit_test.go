package safeframe

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

const (
	testW, testH = 120, 70
	testN        = 4
)

func writeTestFrame(t *testing.T, dir, name string, paint func(*image.RGBA, int)) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, testW, testH))
	seed := int(name[len(name)-1] - '0')
	for y := 0; y < testH; y++ {
		for x := 0; x < testW; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*2 + seed*13) % 200),
				G: uint8((y*3 + seed*7) % 180),
				B: uint8((x + y + seed*11) % 160),
				A: 255,
			})
		}
	}
	blockX := 15 + seed*7
	for y := 25; y < 40; y++ {
		for x := blockX; x < blockX+18; x++ {
			img.SetRGBA(x%testW, y, color.RGBA{R: 225, G: 210, B: 80, A: 255})
		}
	}
	paint(img, seed)
	path := filepath.Join(dir, name+".png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, img); err != nil {
		t.Fatal(err)
	}
	return name + ".png"
}

func testOverlay() func(*image.RGBA, int) {
	return func(img *image.RGBA, seed int) {
		const insetX, insetY = 10, 8
		white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
		for x := insetX; x < testW-insetX; x++ {
			img.SetRGBA(x, insetY, white)
			img.SetRGBA(x, testH-insetY, white)
		}
		for y := insetY; y < testH-insetY; y++ {
			img.SetRGBA(insetX, y, white)
			img.SetRGBA(testW-insetX, y, white)
		}
		cx, cy := testW/2, testH/2
		for x := cx - 5; x <= cx+5; x++ {
			img.SetRGBA(x, cy, white)
		}
		for y := cy - 5; y <= cy+5; y++ {
			img.SetRGBA(cx, y, white)
		}
	}
}

func testRealLine() func(*image.RGBA, int) {
	return func(img *image.RGBA, seed int) {
		x := 82 + seed%2
		offWhite := color.RGBA{R: 247, G: 245, B: 239, A: 255}
		for y := 10; y < 60; y++ {
			img.SetRGBA(x, y, offWhite)
		}
	}
}

func noopPaint() func(*image.RGBA, int) {
	return func(img *image.RGBA, seed int) {}
}

func renderPair(t *testing.T, dir, id string, proxyPaint, originalPaint func(*image.RGBA, int)) ([]string, []string) {
	t.Helper()
	proxy, original := make([]string, testN), make([]string, testN)
	for i := 1; i <= testN; i++ {
		proxy[i-1] = writeTestFrame(t, dir,
			filepath.Join(id+"_proxy_f"+string(rune('0'+i))), proxyPaint)
		original[i-1] = writeTestFrame(t, dir,
			filepath.Join(id+"_original_f"+string(rune('0'+i))), originalPaint)
	}
	return proxy, original
}

func findVerdict(report Report, id string) Verdict {
	for _, clip := range report.Clips {
		if clip.ID == id {
			return clip.Verdict
		}
	}
	return ""
}

func TestAuditDistinguishesBakeFromRealContent(t *testing.T) {
	dir := t.TempDir()
	bakedProxy, bakedOriginal := renderPair(t, dir, "baked", testOverlay(), noopPaint())
	realProxy, realOriginal := renderPair(t, dir, "real", testRealLine(), testRealLine())

	manifest := Manifest{
		Clips: []Clip{
			{
				ID: "baked",
				Proxy: MediaRef{
					File: "baked_proxy.mov", FrameSamples: bakedProxy,
				},
				Original: &MediaRef{
					File: "baked_original.mov", FrameSamples: bakedOriginal,
				},
			},
			{
				ID: "real",
				Proxy: MediaRef{
					File: "real_proxy.mov", FrameSamples: realProxy,
				},
				Original: &MediaRef{
					File: "real_original.mov", FrameSamples: realOriginal,
				},
			},
		},
	}

	report, err := Audit(manifest, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := findVerdict(report, "baked"); got != VerdictBaked {
		t.Fatalf("baked clip verdict = %q, want %q", got, VerdictBaked)
	}
	if got := findVerdict(report, "real"); got != VerdictClean {
		t.Fatalf("real-line clip verdict = %q, want %q", got, VerdictClean)
	}
	if len(report.Affected) != 1 || report.Affected[0] != "baked" {
		t.Fatalf("affected = %v, want [baked]", report.Affected)
	}
}

func TestAuditReviewAndCleanCases(t *testing.T) {
	dir := t.TempDir()

	noOrigProxy := make([]string, testN)
	for i := 1; i <= testN; i++ {
		name := filepath.Join("noorig_proxy_f" + string(rune('0'+i)))
		noOrigProxy[i-1] = writeTestFrame(t, dir, name, testOverlay())
	}

	partialProxy, partialOriginal := renderPair(t, dir, "partial",
		func(img *image.RGBA, seed int) {
			if seed >= 3 {
				testOverlay()(img, seed)
			}
		}, noopPaint())

	cleanProxy, cleanOriginal := renderPair(t, dir, "clean", noopPaint(), noopPaint())

	manifest := Manifest{
		Clips: []Clip{
			{
				ID:    "noorig",
				Proxy: MediaRef{File: "noorig_proxy.mov", FrameSamples: noOrigProxy},
			},
			{
				ID:       "partial",
				Proxy:    MediaRef{FrameSamples: partialProxy},
				Original: &MediaRef{FrameSamples: partialOriginal},
			},
			{
				ID:       "clean",
				Proxy:    MediaRef{FrameSamples: cleanProxy},
				Original: &MediaRef{FrameSamples: cleanOriginal},
			},
		},
	}

	report, err := Audit(manifest, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := findVerdict(report, "noorig"); got != VerdictReview {
		t.Fatalf("no-original clip verdict = %q, want %q", got, VerdictReview)
	}
	if got := findVerdict(report, "partial"); got != VerdictReview {
		t.Fatalf("partially baked clip verdict = %q, want %q", got, VerdictReview)
	}
	if got := findVerdict(report, "clean"); got != VerdictClean {
		t.Fatalf("clean clip verdict = %q, want %q", got, VerdictClean)
	}
}

func TestAuditUsesCustomOverlayColor(t *testing.T) {
	dir := t.TempDir()
	redFrame := func(img *image.RGBA, seed int) {
		const insetX, insetY = 10, 8
		red := color.RGBA{R: 255, G: 32, B: 32, A: 255}
		for x := insetX; x < testW-insetX; x++ {
			img.SetRGBA(x, insetY, red)
			img.SetRGBA(x, testH-insetY, red)
		}
		for y := insetY; y < testH-insetY; y++ {
			img.SetRGBA(insetX, y, red)
			img.SetRGBA(testW-insetX, y, red)
		}
	}
	proxy, original := renderPair(t, dir, "red", redFrame, noopPaint())
	manifest := Manifest{
		Clips: []Clip{{
			ID:            "red",
			Proxy:         MediaRef{FrameSamples: proxy},
			Original:      &MediaRef{FrameSamples: original},
			ExpectedColor: &ColorSpec{Name: "monitor red", RGB: RGB{R: 255, G: 32, B: 32}, Tolerance: 20},
		}},
	}
	report, err := Audit(manifest, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := findVerdict(report, "red"); got != VerdictBaked {
		t.Fatalf("red overlay verdict = %q, want %q", got, VerdictBaked)
	}
}

func TestAuditRejectsBadManifest(t *testing.T) {
	dir := t.TempDir()
	cases := []Manifest{
		{Clips: nil},
		{Clips: []Clip{{ID: "x"}}},
		{Clips: []Clip{{ID: "x", Proxy: MediaRef{FrameSamples: []string{"a.png"}}},
			{ID: "x", Proxy: MediaRef{FrameSamples: []string{"b.png"}}}}},
	}
	for i, manifest := range cases {
		if _, err := Audit(manifest, dir, DefaultConfig()); err == nil {
			t.Fatalf("case %d: expected validation error", i)
		}
	}
}

func TestAuditHandlesDifferentProxyOriginalDimensions(t *testing.T) {
	dir := t.TempDir()
	const smallW, smallH = testW / 2, testH / 2

	writeSmall := func(name string, paint func(*image.RGBA, int)) string {
		img := image.NewRGBA(image.Rect(0, 0, smallW, smallH))
		seed := int(name[len(name)-1] - '0')
		for y := 0; y < smallH; y++ {
			for x := 0; x < smallW; x++ {
				img.SetRGBA(x, y, color.RGBA{
					R: uint8((x*2 + seed*13) % 200),
					G: uint8((y*3 + seed*7) % 180),
					B: uint8((x + y + seed*11) % 160),
					A: 255,
				})
			}
		}
		path := filepath.Join(dir, name+".png")
		file, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		if err := png.Encode(file, img); err != nil {
			t.Fatal(err)
		}
		return name + ".png"
	}

	proxyNames := make([]string, testN)
	originalNames := make([]string, testN)
	for i := 1; i <= testN; i++ {
		suffix := string(rune('0' + i))
		proxyNames[i-1] = writeTestFrame(t, dir,
			"scaled_proxy_f"+suffix, testOverlay())
		originalNames[i-1] = writeSmall("scaled_original_f"+suffix,
			func(*image.RGBA, int) {})
	}

	manifest := Manifest{
		Clips: []Clip{{
			ID:       "scaled",
			Proxy:    MediaRef{FrameSamples: proxyNames},
			Original: &MediaRef{FrameSamples: originalNames},
		}},
	}
	report, err := Audit(manifest, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if got := findVerdict(report, "scaled"); got != VerdictBaked {
		t.Fatalf("scaled-dimension clip verdict = %q, want %q", got, VerdictBaked)
	}
}
