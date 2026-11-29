// Command generate creates synthetic proxy/original frame fixtures and ffprobe
// sidecars under examples/. The pictures are deliberately abstract: they exist
// to exercise the evidence channels, not to represent real footage.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
)

const (
	width   = 160
	height  = 90
	samples = 4
)

type rgbColor struct {
	R, G, B uint8
}

type media struct {
	File         string   `json:"file,omitempty"`
	ProbeJSON    string   `json:"probe_json,omitempty"`
	FrameSamples []string `json:"frame_samples"`
}

type colorSpec struct {
	Name      string   `json:"name"`
	RGB       rgbColor `json:"rgb"`
	Tolerance int      `json:"tolerance"`
}

type clip struct {
	ID            string     `json:"id"`
	Proxy         media      `json:"proxy"`
	Original      *media     `json:"original,omitempty"`
	ExpectedColor *colorSpec `json:"expected_overlay_color,omitempty"`
}

type manifest struct {
	FrameRate string `json:"frame_rate,omitempty"`
	Clips     []clip `json:"clips"`
}

type probeStream struct {
	CodecType      string `json:"codec_type"`
	CodecName      string `json:"codec_name"`
	PixFmt         string `json:"pix_fmt"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	ColorPrimaries string `json:"color_primaries,omitempty"`
	ColorTransfer  string `json:"color_transfer,omitempty"`
	ColorSpace     string `json:"color_space,omitempty"`
}

type probeFile struct {
	Streams []probeStream `json:"streams"`
}

func main() {
	out := flag.String("out", "examples", "output directory")
	flag.Parse()
	framesDir := filepath.Join(*out, "frames")
	probeDir := filepath.Join(*out, "probes")
	must(os.MkdirAll(framesDir, 0o755))
	must(os.MkdirAll(probeDir, 0o755))

	white := rgbColor{R: 255, G: 255, B: 255}
	clips := []clip{
		makeBakedClip(framesDir, probeDir, "A001C002"),
		makeCleanClip(framesDir, probeDir, "A001C003"),
		makeRealLineClip(framesDir, probeDir, "A002C001", white),
		makePartialClip(framesDir, probeDir, "A002C005", white),
		makeNoOriginalClip(framesDir, probeDir, "A003C001", white),
	}

	data, err := json.MarshalIndent(manifest{FrameRate: "24", Clips: clips}, "", "  ")
	must(err)
	data = append(data, '\n')
	must(os.WriteFile(filepath.Join(*out, "manifest.json"), data, 0o644))
	fmt.Printf("wrote %s/manifest.json with %d clips and %d synthetic frames\n",
		*out, len(clips), len(clips)*2*samples)
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "generate:", err)
		os.Exit(1)
	}
}

// sceneFrame paints an abstract moving scene: gradients plus a bright moving
// block, so inter-frame motion statistics stay nonzero.
func sceneFrame(seed int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*2 + seed*13) % 200),
				G: uint8((y*3 + seed*7) % 180),
				B: uint8((x + y + seed*11) % 160),
				A: 255,
			})
		}
	}
	blockX := 20 + seed*9
	for y := 30; y < 48; y++ {
		for x := blockX; x < blockX+24; x++ {
			img.SetRGBA(x%width, y, color.RGBA{R: 230, G: 220, B: 90, A: 255})
		}
	}
	return img
}

// paintSafetyFrame draws a symmetric inset rectangle at a fixed position.
func paintSafetyFrame(img *image.RGBA, c rgbColor) {
	const insetX, insetY, thickness = 14, 10, 1
	for t := 0; t < thickness; t++ {
		for x := insetX; x < width-insetX; x++ {
			img.SetRGBA(x, insetY+t, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
			img.SetRGBA(x, height-insetY-t, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
		for y := insetY; y < height-insetY; y++ {
			img.SetRGBA(insetX+t, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
			img.SetRGBA(width-insetX-t, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
		}
	}
}

// paintCenterMark draws short opposing ticks that meet at frame center.
func paintCenterMark(img *image.RGBA, c rgbColor) {
	cx, cy := width/2, height/2
	const tick = 6
	for x := cx - tick; x <= cx+tick; x++ {
		img.SetRGBA(x, cy, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
	}
	for y := cy - tick; y <= cy+tick; y++ {
		img.SetRGBA(cx, y, color.RGBA{R: c.R, G: c.G, B: c.B, A: 255})
	}
}

// paintRealArchitecture paints an off-white fixed door-frame-like line that is
// part of the photographed scene: it exists on BOTH proxy and original, sits at
// an asymmetric position, and never forms a centered symmetric rectangle.
func paintRealArchitecture(img *image.RGBA, seed int) {
	x := 108 + seed%3
	for y := 12; y < 78; y++ {
		img.SetRGBA(x, y, color.RGBA{R: 248, G: 246, B: 240, A: 255})
	}
	for yy := 12; yy < 24; yy++ {
		for xx := x; xx < x+18; xx++ {
			img.SetRGBA(xx, yy, color.RGBA{R: 246, G: 244, B: 238, A: 255})
		}
	}
}

func writePNG(dir, name string, img image.Image) string {
	relative := filepath.Join("frames", name+".png")
	file, err := os.Create(filepath.Join(dir, name+".png"))
	must(err)
	must(png.Encode(file, img))
	must(file.Close())
	return relative
}

func writeProbe(dir, name string, stream probeStream) string {
	relative := filepath.Join("probes", name+".json")
	data, err := json.MarshalIndent(probeFile{Streams: []probeStream{stream}}, "", "  ")
	must(err)
	must(os.WriteFile(filepath.Join(dir, name+".json"), append(data, '\n'), 0o644))
	return relative
}

func frameNames(prefix string, n int) []string {
	names := make([]string, n)
	for i := range names {
		names[i] = filepath.Join("frames", fmt.Sprintf("%s_f%d.png", prefix, i+1))
	}
	return names
}

func proxyProbe(name string, w, h int) probeStream {
	return probeStream{
		CodecType: "video", CodecName: "h264", PixFmt: "yuv420p",
		Width: w, Height: h, ColorPrimaries: "bt709", ColorTransfer: "bt709",
		ColorSpace: "bt709",
	}
}

func originalProbe(name string, w, h int) probeStream {
	return probeStream{
		CodecType: "video", CodecName: "prores", PixFmt: "yuv422p10le",
		Width: w, Height: h, ColorPrimaries: "bt2020", ColorTransfer: "smpte2084",
		ColorSpace: "bt2020nc",
	}
}

func writeSide(dir string, prefix string, proxy, original probeStream) (string, string) {
	return writeProbe(dir, prefix+"_proxy", proxy),
		writeProbe(dir, prefix+"_original", original)
}

func makeBakedClip(framesDir, probeDir, id string) clip {
	white := rgbColor{R: 255, G: 255, B: 255}
	proxyNames, originalNames := writePair(framesDir, id,
		func(img *image.RGBA, seed int) {
			paintSafetyFrame(img, white)
			paintCenterMark(img, white)
		},
		func(img *image.RGBA, seed int) {},
	)
	proxyProbePath, originalProbePath := writeSide(probeDir, id,
		proxyProbe(id, width, height), originalProbe(id, width, height))
	return clip{
		ID: id,
		Proxy: media{
			File: id + "_proxy.mov", ProbeJSON: proxyProbePath, FrameSamples: proxyNames,
		},
		Original: &media{
			File: id + "_original.mov", ProbeJSON: originalProbePath, FrameSamples: originalNames,
		},
		ExpectedColor: &colorSpec{
			Name: "monitor white", RGB: white, Tolerance: 26,
		},
	}
}

func makeCleanClip(framesDir, probeDir, id string) clip {
	proxyNames, originalNames := writePair(framesDir, id,
		func(img *image.RGBA, seed int) {},
		func(img *image.RGBA, seed int) {},
	)
	proxyProbePath, originalProbePath := writeSide(probeDir, id,
		proxyProbe(id, width, height), originalProbe(id, width, height))
	return clip{
		ID: id,
		Proxy: media{
			File: id + "_proxy.mov", ProbeJSON: proxyProbePath, FrameSamples: proxyNames,
		},
		Original: &media{
			File: id + "_original.mov", ProbeJSON: originalProbePath, FrameSamples: originalNames,
		},
	}
}

func makeRealLineClip(framesDir, probeDir, id string, white rgbColor) clip {
	proxyNames, originalNames := writePair(framesDir, id,
		func(img *image.RGBA, seed int) { paintRealArchitecture(img, seed) },
		func(img *image.RGBA, seed int) { paintRealArchitecture(img, seed) },
	)
	proxyProbePath, originalProbePath := writeSide(probeDir, id,
		proxyProbe(id, width, height), originalProbe(id, width, height))
	return clip{
		ID: id,
		Proxy: media{
			File: id + "_proxy.mov", ProbeJSON: proxyProbePath, FrameSamples: proxyNames,
		},
		Original: &media{
			File: id + "_original.mov", ProbeJSON: originalProbePath, FrameSamples: originalNames,
		},
		ExpectedColor: &colorSpec{
			Name: "monitor white", RGB: white, Tolerance: 26,
		},
	}
}

// writePair renders matching proxy/original sample sets. Proxy and original
// share the same scene at each index, simulating matched source timecodes.
func writePair(
	framesDir, id string,
	proxyPaint, originalPaint func(*image.RGBA, int),
) (proxyNames, originalNames []string) {
	proxyNames = frameNames(id+"_proxy", samples)
	originalNames = frameNames(id+"_original", samples)
	for i := 0; i < samples; i++ {
		proxy := sceneFrame(i + 1)
		original := sceneFrame(i + 1)
		proxyPaint(proxy, i+1)
		originalPaint(original, i+1)
		writePNG(framesDir, fmt.Sprintf("%s_proxy_f%d", id, i+1), proxy)
		writePNG(framesDir, fmt.Sprintf("%s_original_f%d", id, i+1), original)
	}
	return proxyNames, originalNames
}

func makePartialClip(framesDir, probeDir, id string, white rgbColor) clip {
	proxyNames, originalNames := writePair(framesDir, id,
		func(img *image.RGBA, seed int) {
			// Monitor feed only enabled from the third sample onward.
			if seed >= 3 {
				paintSafetyFrame(img, white)
				paintCenterMark(img, white)
			}
		},
		func(img *image.RGBA, seed int) {},
	)
	proxyProbePath, originalProbePath := writeSide(probeDir, id,
		proxyProbe(id, width, height), originalProbe(id, width, height))
	return clip{
		ID: id,
		Proxy: media{
			File: id + "_proxy.mov", ProbeJSON: proxyProbePath, FrameSamples: proxyNames,
		},
		Original: &media{
			File: id + "_original.mov", ProbeJSON: originalProbePath, FrameSamples: originalNames,
		},
		ExpectedColor: &colorSpec{
			Name: "monitor white", RGB: white, Tolerance: 26,
		},
	}
}

func makeNoOriginalClip(framesDir, probeDir, id string, white rgbColor) clip {
	proxyNames := frameNames(id+"_proxy", samples)
	for i := 0; i < samples; i++ {
		img := sceneFrame(i + 1)
		paintSafetyFrame(img, white)
		paintCenterMark(img, white)
		writePNG(framesDir, fmt.Sprintf("%s_proxy_f%d", id, i+1), img)
	}
	proxyProbePath := writeProbe(probeDir, id+"_proxy", proxyProbe(id, width, height))
	return clip{
		ID: id,
		Proxy: media{
			File: id + "_proxy.mov", ProbeJSON: proxyProbePath, FrameSamples: proxyNames,
		},
		ExpectedColor: &colorSpec{
			Name: "monitor white", RGB: white, Tolerance: 26,
		},
	}
}
