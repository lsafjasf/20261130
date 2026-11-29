// Package media scans camera media trees, recovers identity metadata and
// builds a deterministic migration plan.
package media

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// ClipExtensions are treated as camera clips. Everything else is ignored
// unless it is a recognized sidecar.
var ClipExtensions = map[string]bool{
	".mp4": true, ".mov": true, ".m4v": true, ".mxf": true,
	".braw": true, ".r3d": true, ".ari": true, ".crm": true,
	".cin": true, ".arx": true, ".dng": true,
}

// SidecarExtensions carry metadata for one clip.
var SidecarExtensions = map[string]bool{
	".xml": true, ".srt": true, ".json": true, ".csv": true,
	".txt": true, ".meta": true,
}

// DirectoryMetadataFiles hold metadata for every clip under the directory.
var DirectoryMetadataFiles = map[string]bool{
	"camera.meta": true,
	"device.meta": true,
	"camera.xml":  true,
}

// Tree holds every clip and sidecar discovered under a set of roots.
type Tree struct {
	Clips    []string // absolute clip paths, sorted
	Sidecars []string // absolute sidecar paths, sorted
}

// Scan walks roots in a stable order and collects clips and sidecars.
func Scan(roots []string) (Tree, error) {
	var t Tree
	for _, root := range roots {
		abs, err := filepath.Abs(root)
		if err != nil {
			return t, err
		}
		err = filepath.WalkDir(abs, func(path string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(path))
			base := strings.ToLower(d.Name())
			switch {
			case ClipExtensions[ext]:
				t.Clips = append(t.Clips, path)
			case SidecarExtensions[ext] || DirectoryMetadataFiles[base]:
				t.Sidecars = append(t.Sidecars, path)
			}
			return nil
		})
		if err != nil {
			return t, err
		}
	}
	sort.Strings(t.Clips)
	sort.Strings(t.Sidecars)
	return t, nil
}

// Stem returns the clip name without extension, used to pair sidecars.
func Stem(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

// IsSidecarFor reports whether sidecar belongs to clip by stem or prefix.
func IsSidecarFor(clip, sidecar string) bool {
	clipStem := Stem(clip)
	sideStem := Stem(sidecar)
	if sideStem == clipStem {
		return true
	}
	return strings.HasPrefix(sideStem, clipStem+".") ||
		strings.HasPrefix(sideStem, clipStem+"_")
}
