package safeframe

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

type raster struct {
	path          string
	width, height int
	rgb           []uint8
}

func loadRaster(path string) (raster, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return raster{}, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return raster{}, fmt.Errorf("decode %s: %w", path, err)
	}
	bounds := decoded.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return raster{}, fmt.Errorf("decode %s: empty image", path)
	}
	rgb := make([]uint8, width*height*3)
	index := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, _ := decoded.At(x, y).RGBA()
			rgb[index] = uint8(r >> 8)
			rgb[index+1] = uint8(g >> 8)
			rgb[index+2] = uint8(b >> 8)
			index += 3
		}
	}
	return raster{path: path, width: width, height: height, rgb: rgb}, nil
}

func (fr raster) at(x, y int) (r, g, b uint8) {
	index := (y*fr.width + x) * 3
	return fr.rgb[index], fr.rgb[index+1], fr.rgb[index+2]
}

func withinChannel(value, target uint8, tolerance int) bool {
	delta := int(value) - int(target)
	if delta < 0 {
		delta = -delta
	}
	return delta <= tolerance
}

// colorMask marks pixels matching the overlay color specification.
func colorMask(fr raster, color ColorSpec) []bool {
	mask := make([]bool, fr.width*fr.height)
	for i := 0; i < len(mask); i++ {
		index := i * 3
		mask[i] = withinChannel(fr.rgb[index], color.RGB.R, color.Tolerance) &&
			withinChannel(fr.rgb[index+1], color.RGB.G, color.Tolerance) &&
			withinChannel(fr.rgb[index+2], color.RGB.B, color.Tolerance)
	}
	return mask
}

// motionFraction returns the fraction of pixels whose picture content changes
// between two equal-size frames. Overlay pixels stay constant even when the
// underlying scene moves, which is what separates a bake from real content.
func motionFraction(a, b raster, threshold uint8) (float64, error) {
	if a.width != b.width || a.height != b.height {
		return 0, fmt.Errorf("dimensions differ: %dx%d versus %dx%d",
			a.width, a.height, b.width, b.height)
	}
	var changed uint64
	for i := 0; i < len(a.rgb); i++ {
		delta := int(a.rgb[i]) - int(b.rgb[i])
		if delta < 0 {
			delta = -delta
		}
		if delta > int(threshold) {
			changed++
		}
	}
	return float64(changed) / float64(len(a.rgb)), nil
}

// stabilityStats compares equal-size masks across time. Stable pixels are mask
// pixels whose underlying RGB never varies beyond the stability tolerance.
func stabilityStats(frames []raster, masks [][]bool, tolerance int) (stableFraction, candidateFraction float64) {
	if len(frames) == 0 {
		return 0, 0
	}
	for _, frame := range frames[1:] {
		if frame.width != frames[0].width || frame.height != frames[0].height {
			// Same-side samples must share dimensions; a mismatch means the
			// manifest paired frames from different sources.
			return 0, 0
		}
	}
	pixels := frames[0].width * frames[0].height
	var candidatePixels, stablePixels uint64
	for pixel := 0; pixel < pixels; pixel++ {
		candidate := false
		for _, mask := range masks {
			if mask[pixel] {
				candidate = true
				break
			}
		}
		if !candidate {
			continue
		}
		candidatePixels++
		base := pixel * 3
		stable := true
		for frame := 1; frame < len(frames); frame++ {
			rgb := frames[frame].rgb
			for channel := 0; channel < 3; channel++ {
				delta := int(rgb[base+channel]) - int(frames[0].rgb[base+channel])
				if delta < 0 {
					delta = -delta
				}
				if delta > tolerance {
					stable = false
				}
			}
		}
		if stable {
			stablePixels++
		}
	}
	if candidatePixels == 0 {
		return 0, 0
	}
	return float64(stablePixels) / float64(candidatePixels),
		float64(candidatePixels) / float64(pixels)
}

// resizeMaskNearest scales a mask to the target dimensions with nearest
// neighbor sampling, used to align proxy and original coordinates.
func resizeMaskNearest(mask []bool, srcW, srcH, dstW, dstH int) []bool {
	if srcW == dstW && srcH == dstH {
		return mask
	}
	out := make([]bool, dstW*dstH)
	for y := 0; y < dstH; y++ {
		srcY := y * srcH / dstH
		for x := 0; x < dstW; x++ {
			srcX := x * srcW / dstW
			out[y*dstW+x] = mask[srcY*srcW+srcX]
		}
	}
	return out
}

// maskOverlap returns the fraction of proxy candidate pixels also marked on
// the original at matched coordinates.
func maskOverlap(proxyMask, originalMask []bool) float64 {
	var candidates, overlapped uint64
	for i := range proxyMask {
		if !proxyMask[i] {
			continue
		}
		candidates++
		if i < len(originalMask) && originalMask[i] {
			overlapped++
		}
	}
	if candidates == 0 {
		return 0
	}
	return float64(overlapped) / float64(candidates)
}
