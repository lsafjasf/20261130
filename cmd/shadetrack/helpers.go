package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"shadetrack/internal/color"
	"shadetrack/internal/model"
	"shadetrack/internal/output"
)

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}

func writeFile(path string, fn func(*os.File) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return fn(f)
}

func srgbTriplet(r, g, b float64) (float64, float64, float64) {
	return color.SRGBToLinear(r), color.SRGBToLinear(g), color.SRGBToLinear(b)
}

// writeKeyframeLUTs emits one .cube per camera at evenly spaced keyframes.
// Intermediate frames are obtained by linear time interpolation of the
// multipliers in corrections.json.
func writeKeyframeLUTs(res *model.SolveResult, outDir string) error {
	every := res.Config.KeyframeEvery
	if every < 1 {
		every = 12
	}
	idxByCam := map[string]int{}
	for ti, t := range res.Times {
		if ti%every != 0 && ti != len(res.Times)-1 {
			continue
		}
		for _, c := range res.Corrections {
			if c.Time != t {
				continue
			}
			idxByCam[c.Camera]++
			name := fmt.Sprintf("%s_kf%03d_t%07.2f.cube", c.Camera, idxByCam[c.Camera], c.Time)
			path := filepath.Join(outDir, "luts", name)
			if err := writeFile(path, func(f *os.File) error {
				return output.WriteCube(f, c, res.Config.LUTSize)
			}); err != nil {
				return err
			}
		}
	}
	return nil
}
