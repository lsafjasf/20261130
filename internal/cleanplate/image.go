package cleanplate

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

type loadedFrame struct {
	path   string
	width  int
	height int
	img    image.Image
	digest [sha256.Size]byte
}

func loadFrame(path string) (loadedFrame, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return loadedFrame{}, err
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return loadedFrame{}, fmt.Errorf("decode %s: %w", path, err)
	}
	bounds := img.Bounds()
	if bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return loadedFrame{}, fmt.Errorf("decode %s: empty image", path)
	}
	return loadedFrame{
		path:   path,
		width:  bounds.Dx(),
		height: bounds.Dy(),
		img:    img,
		digest: sha256.Sum256(raw),
	}, nil
}

func fileDigest(path string) ([sha256.Size]byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(raw), nil
}

func compareFrames(position string, ref, candidate loadedFrame, regions []Region, cfg Config) FrameCheck {
	check := FrameCheck{
		Position:  position,
		Reference: ref.path,
		Candidate: candidate.path,
		Width:     ref.width,
		Height:    ref.height,
	}
	if ref.width != candidate.width || ref.height != candidate.height {
		check.Mismatch = true
		check.Error = fmt.Sprintf("dimensions differ: reference %dx%d, candidate %dx%d",
			ref.width, ref.height, candidate.width, candidate.height)
		return check
	}

	regionStats := make([]regionAccumulator, len(regions))
	for i, region := range regions {
		regionStats[i] = regionAccumulator{region: region}
	}

	var totalDiff uint64
	var changed uint64
	refBounds := ref.img.Bounds()
	candBounds := candidate.img.Bounds()
	for y := 0; y < ref.height; y++ {
		for x := 0; x < ref.width; x++ {
			rr, rg, rb := rgb8(ref.img.At(refBounds.Min.X+x, refBounds.Min.Y+y))
			cr, cg, cb := rgb8(candidate.img.At(candBounds.Min.X+x, candBounds.Min.Y+y))
			dr := absDiff(rr, cr)
			dg := absDiff(rg, cg)
			db := absDiff(rb, cb)
			totalDiff += uint64(dr) + uint64(dg) + uint64(db)
			if dr > cfg.PixelThreshold || dg > cfg.PixelThreshold || db > cfg.PixelThreshold {
				changed++
			}
			for i := range regionStats {
				if regionStats[i].contains(x, y) {
					regionStats[i].add(dr, dg, db, cfg.PixelThreshold)
				}
			}
		}
	}

	pixels := uint64(ref.width) * uint64(ref.height)
	if pixels > 0 {
		check.MAE = float64(totalDiff) / float64(pixels*3*255)
		check.ChangedFraction = float64(changed) / float64(pixels)
	}
	check.Exact = totalDiff == 0
	check.Mismatch = check.MAE > cfg.MaxMAE || check.ChangedFraction > cfg.MaxChangedFraction
	check.Regions = make([]RegionCheck, 0, len(regionStats))
	for _, stat := range regionStats {
		check.Regions = append(check.Regions, stat.result())
	}
	return check
}

func rgb8(c interface{ RGBA() (r, g, b, a uint32) }) (uint8, uint8, uint8) {
	r, g, b, _ := c.RGBA()
	return uint8(r >> 8), uint8(g >> 8), uint8(b >> 8)
}

func absDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}

type regionAccumulator struct {
	region  Region
	pixels  uint64
	total   uint64
	changed uint64
}

func (a *regionAccumulator) contains(x, y int) bool {
	return x >= a.region.X && y >= a.region.Y &&
		x < a.region.X+a.region.Width && y < a.region.Y+a.region.Height
}

func (a *regionAccumulator) add(dr, dg, db, threshold uint8) {
	a.pixels++
	a.total += uint64(dr) + uint64(dg) + uint64(db)
	if dr > threshold || dg > threshold || db > threshold {
		a.changed++
	}
}

func (a regionAccumulator) result() RegionCheck {
	result := RegionCheck{
		Name:   a.region.Name,
		X:      a.region.X,
		Y:      a.region.Y,
		Width:  a.region.Width,
		Height: a.region.Height,
	}
	if a.pixels == 0 {
		return result
	}
	result.MAE = float64(a.total) / float64(a.pixels*3*255)
	result.ChangedFraction = float64(a.changed) / float64(a.pixels)
	return result
}
