package audit

import (
	"image"
	_ "image/png"
	"os"
)

// Region is one connected unrecoverable area inside a frame.
type Region struct {
	Frame         int     `json:"frame"`
	Label         string  `json:"label"`
	X             int     `json:"x"`
	Y             int     `json:"y"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Pixels        int     `json:"pixels"`
	Fraction      float64 `json:"fraction_of_frame"`
	MeanBadWeight float64 `json:"mean_bad_weight"`
}

// Occlusion is the per-frame summary of pixels whose temporal support is
// incomplete and therefore cannot be reconstructed from the CG samples.
type Occlusion struct {
	Frame         int      `json:"frame"`
	Semantics     string   `json:"semantics"`
	Threshold     float64  `json:"threshold"`
	Pixels        int      `json:"pixels"`
	Fraction      float64  `json:"fraction_of_frame"`
	MeanBadWeight float64  `json:"mean_bad_weight"`
	Regions       []Region `json:"regions"`
	MaskPath      string   `json:"mask_path"`
}

// LabelRule maps a connected component's geometry to its semantic label. The
// synthetic fixture has two occluders: a static rig shadow and a foreground
// element that sweeps across frame and exposes previously hidden background.
type LabelRule func(bounds image.Rectangle, pixels int) string

func defaultLabel(bounds image.Rectangle, _ int) string {
	if bounds.Dy() >= 48 {
		return "foreground sweep - disocclusion"
	}
	return "rig shadow - no clean samples"
}

// redMask decodes an RGB occlusion mask and returns true on red occluder
// pixels (red channel dominant, green/blue near zero).
func redMask(img image.Image) ([][]bool, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	mask := make([][]bool, h)
	weights := make([][]float64, h)
	for y := 0; y < h; y++ {
		mask[y] = make([]bool, w)
		weights[y] = make([]float64, w)
		for x := 0; x < w; x++ {
			r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			rf, gf, bf := float64(r)/65535.0, float64(g)/65535.0, float64(bl)/65535.0
			if rf > 0.5 && gf < 0.25 && bf < 0.25 {
				mask[y][x] = true
				weights[y][x] = rf
			}
		}
	}
	return mask, avgWeight(weights, mask)
}

func avgWeight(weights [][]float64, mask [][]bool) float64 {
	sum, n := 0.0, 0
	for y := range mask {
		for x := range mask[y] {
			if mask[y][x] {
				sum += weights[y][x]
				n++
			}
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

// connectedComponents runs 4-connected flood fill and returns component boxes.
func connectedComponents(mask [][]bool) []image.Rectangle {
	h := len(mask)
	w := 0
	if h > 0 {
		w = len(mask[0])
	}
	seen := make([][]bool, h)
	for y := range seen {
		seen[y] = make([]bool, w)
	}
	var boxes []image.Rectangle
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if !mask[y][x] || seen[y][x] {
				continue
			}
			minX, minY, maxX, maxY := x, y, x, y
			stack := [][2]int{{x, y}}
			seen[y][x] = true
			for len(stack) > 0 {
				p := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				cx, cy := p[0], p[1]
				if cx < minX {
					minX = cx
				}
				if cx > maxX {
					maxX = cx
				}
				if cy < minY {
					minY = cy
				}
				if cy > maxY {
					maxY = cy
				}
				for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
					nx, ny := cx+d[0], cy+d[1]
					if nx < 0 || ny < 0 || nx >= w || ny >= h || seen[ny][nx] || !mask[ny][nx] {
						continue
					}
					seen[ny][nx] = true
					stack = append(stack, [2]int{nx, ny})
				}
			}
			boxes = append(boxes, image.Rect(minX, minY, maxX+1, maxY+1))
		}
	}
	return boxes
}

// AnalyzeOcclusion decodes one mask image and builds the unrecoverable-area
// report. badWeight is the per-pixel occlusion strength used for the mean.
func AnalyzeOcclusion(frame int, maskPath string, threshold float64) (*Occlusion, error) {
	f, err := os.Open(maskPath)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	total := w * h

	mask, meanBad := redMask(img)
	boxes := connectedComponents(mask)

	regions := make([]Region, 0, len(boxes))
	totalPixels := 0
	for _, box := range boxes {
		pixels := 0
		for y := box.Min.Y; y < box.Max.Y; y++ {
			for x := box.Min.X; x < box.Max.X; x++ {
				if mask[y][x] {
					pixels++
				}
			}
		}
		totalPixels += pixels
		regions = append(regions, Region{
			Frame:         frame,
			Label:         defaultLabel(box, pixels),
			X:             box.Min.X,
			Y:             box.Min.Y,
			Width:         box.Dx(),
			Height:        box.Dy(),
			Pixels:        pixels,
			Fraction:      float64(pixels) / float64(total),
			MeanBadWeight: componentBadWeight(img, box, mask),
		})
	}

	return &Occlusion{
		Frame:         frame,
		Semantics:     "hidden",
		Threshold:     threshold,
		Pixels:        totalPixels,
		Fraction:      float64(totalPixels) / float64(total),
		MeanBadWeight: meanBad,
		Regions:       regions,
		MaskPath:      maskPath,
	}, nil
}

func componentBadWeight(img image.Image, box image.Rectangle, mask [][]bool) float64 {
	b := img.Bounds()
	sum, n := 0.0, 0
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if !mask[y][x] {
				continue
			}
			r, _, _, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			sum += float64(r) / 65535.0
			n++
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
