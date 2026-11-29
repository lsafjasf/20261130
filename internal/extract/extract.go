// Package extract turns decoded video frames plus region-of-interest
// annotations into model.Observation measurements. It only uses the standard
// library image decoders (png, jpeg), so no third-party deps are required.
package extract

import (
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"shadetrack/internal/color"
	"shadetrack/internal/model"
)

// ROI annotates one rectangular region in a frame.
type ROI struct {
	Kind        string `json:"kind"` // gray | skin | overlap
	AnchorID    string `json:"anchorId"`
	Camera      string `json:"camera"`
	OtherCamera string `json:"otherCamera,omitempty"`
	X0          int    `json:"x0"`
	Y0          int    `json:"y0"`
	X1          int    `json:"x1"`
	Y1          int    `json:"y1"`
}

// FrameInput points at one extracted video frame and its ROIs.
type FrameInput struct {
	Time  float64 `json:"time"`
	Path  string  `json:"path"`
	Space string  `json:"space"` // "linear" or "srgb" (default srgb)
	ROIs  []ROI   `json:"rois"`
}

// Manifest is the extract command input file.
type Manifest struct {
	Cameras []string     `json:"cameras"`
	Frames  []FrameInput `json:"frames"`
}

// LoadManifest reads and validates an annotation manifest.
func LoadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	if len(m.Frames) == 0 {
		return nil, fmt.Errorf("manifest has no frames")
	}
	return &m, nil
}

func decodeFrame(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return img, nil
}

func toLinearRGBA(img image.Image, x, y int, srgb bool) color.RGB {
	r, g, b, _ := img.At(x, y).RGBA()
	norm := func(v uint32) float64 { return float64(v) / 65535.0 }
	pr, pg, pb := norm(r), norm(g), norm(b)
	if !srgb {
		return color.RGB{R: pr, G: pg, B: pb}
	}
	return color.RGB{R: color.SRGBToLinear(pr), G: color.SRGBToLinear(pg), B: color.SRGBToLinear(pb)}
}

// patchStats samples an ROI, optionally gating pixels (skin), and returns the
// robust mean, pooled std and accepted pixel count.
func patchStats(img image.Image, roi ROI, srgb bool) (color.RGB, float64, int) {
	bounds := img.Bounds()
	x0 := max(bounds.Min.X, roi.X0)
	y0 := max(bounds.Min.Y, roi.Y0)
	x1 := min(bounds.Max.X, roi.X1)
	y1 := min(bounds.Max.Y, roi.Y1)
	var samples []color.RGB
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			px := toLinearRGBA(img, x, y, srgb)
			if roi.Kind == "skin" && !color.IsSkin(px) {
				continue
			}
			samples = append(samples, px)
		}
	}
	if len(samples) == 0 {
		return color.RGB{}, 0, 0
	}
	mean := color.Mean(samples)
	std := color.Std(samples)
	pooled := (std.R + std.G + std.B) / 3
	return mean, pooled, len(samples)
}

// Run processes every frame and returns a measurement file ready for solving.
func Run(m *Manifest, baseDir string) (model.MeasurementFile, error) {
	out := model.MeasurementFile{Space: "linear", Cameras: m.Cameras}
	cache := map[string]image.Image{}
	for _, frame := range m.Frames {
		img, ok := cache[frame.Path]
		if !ok {
			var err error
			img, err = decodeFrame(filepath.Join(baseDir, frame.Path))
			if err != nil {
				return out, err
			}
			cache[frame.Path] = img
		}
		srgb := frame.Space != "linear"
		for _, roi := range frame.ROIs {
			mean, std, n := patchStats(img, roi, srgb)
			if n == 0 {
				continue
			}
			out.Observations = append(out.Observations, model.Observation{
				Time:        frame.Time,
				Camera:      roi.Camera,
				Kind:        roi.Kind,
				AnchorID:    roi.AnchorID,
				R:           mean.R,
				G:           mean.G,
				B:           mean.B,
				Std:         std,
				NPixels:     n,
				OtherCamera: roi.OtherCamera,
			})
		}
	}
	return out, nil
}

// WritePNG is a small helper used by the synth command to emit test frames.
func WritePNG(path string, img *image.RGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
