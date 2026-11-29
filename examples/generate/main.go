// Command generate creates a small synthetic manifest under examples/.
// It is a fixture generator only; the frames do not represent real footage.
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

type framePair struct {
	Head string `json:"head"`
	Tail string `json:"tail"`
}

type overlays struct {
	Subtitles bool `json:"subtitles"`
	Logo      bool `json:"logo"`
}

type delivery struct {
	Name       string    `json:"name"`
	ShotID     string    `json:"shot_id"`
	Kind       string    `json:"kind"`
	Provenance string    `json:"provenance"`
	HeadFrame  int       `json:"head_frame"`
	TailFrame  int       `json:"tail_frame"`
	Frames     framePair `json:"frames"`
	Overlays   *overlays `json:"overlays,omitempty"`
	Operation  string    `json:"operation,omitempty"`
	Derived    string    `json:"derived_from,omitempty"`
}

type region struct {
	Name   string `json:"name"`
	X      int    `json:"x"`
	Y      int    `json:"y"`
	Width  int    `json:"width"`
	Height int    `json:"height"`
}

type shot struct {
	ID             string     `json:"id"`
	ConformID      string     `json:"conform_id"`
	HeadFrame      int        `json:"head_frame"`
	TailFrame      int        `json:"tail_frame"`
	OverlayRegions []region   `json:"overlay_regions"`
	Deliveries     []delivery `json:"deliveries"`
}

type manifest struct {
	FrameRate string `json:"frame_rate"`
	Shots     []shot `json:"shots"`
}

func main() {
	out := flag.String("out", "examples", "output directory")
	flag.Parse()
	framesDir := filepath.Join(*out, "frames")
	if err := os.MkdirAll(framesDir, 0o755); err != nil {
		fatal(err)
	}

	shots := []shot{
		makeShot(framesDir, "SH010", 1001, 1048, false),
		makeShot(framesDir, "SH020", 2101, 2196, true),
		makeShot(framesDir, "SH030", 3201, 3250, true),
	}
	shots[2].Deliveries[1].Operation = "erase"
	shots[2].Deliveries[1].Derived = "burn_v1"

	data, err := json.MarshalIndent(manifest{FrameRate: "24", Shots: shots}, "", "  ")
	if err != nil {
		fatal(err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(filepath.Join(*out, "manifest.json"), data, 0o644); err != nil {
		fatal(err)
	}
	fmt.Printf("wrote %s/manifest.json and %d synthetic frame files\n", *out, len(shots)*4)
}

func makeShot(dir, id string, head, tail int, includeClean bool) shot {
	burned := framePair{
		Head: writeFrame(dir, id+"_burn_head.png", head, true),
		Tail: writeFrame(dir, id+"_burn_tail.png", tail, true),
	}
	deliveries := []delivery{{
		Name:       "burn_v1",
		ShotID:     id,
		Kind:       "burned_in",
		Provenance: "burned_source",
		HeadFrame:  head,
		TailFrame:  tail,
		Frames:     burned,
		Overlays:   &overlays{Subtitles: true, Logo: true},
	}}
	if includeClean {
		deliveries = append(deliveries, delivery{
			Name:       "clean_v2",
			ShotID:     id,
			Kind:       "textless",
			Provenance: "camera_original",
			HeadFrame:  head,
			TailFrame:  tail,
			Frames: framePair{
				Head: writeFrame(dir, id+"_clean_head.png", head, false),
				Tail: writeFrame(dir, id+"_clean_tail.png", tail, false),
			},
		})
	}
	return shot{
		ID:        id,
		ConformID: id,
		HeadFrame: head,
		TailFrame: tail,
		OverlayRegions: []region{
			{Name: "subtitle", X: 30, Y: 68, Width: 100, Height: 16},
			{Name: "logo", X: 130, Y: 3, Width: 28, Height: 16},
		},
		Deliveries: deliveries,
	}
}

func writeFrame(dir, name string, seed int, burned bool) string {
	const width, height = 160, 90
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8((x*3 + y + seed*17) % 180),
				G: uint8((x + y*2 + seed*11) % 180),
				B: uint8((x*2 + y*3 + seed*7) % 180),
				A: 255,
			})
		}
	}
	if burned {
		fill(img, 35, 72, 125, 81, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		fill(img, 135, 5, 154, 16, color.RGBA{R: 255, G: 40, B: 30, A: 255})
	}
	path := filepath.Join(dir, name)
	file, err := os.Create(path)
	if err != nil {
		fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		fatal(err)
	}
	if err := file.Close(); err != nil {
		fatal(err)
	}
	return filepath.Join("frames", name)
}

func fill(img *image.RGBA, x0, y0, x1, y1 int, c color.RGBA) {
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "generate:", err)
	os.Exit(1)
}
