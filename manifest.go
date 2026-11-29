package conform

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Manifest describes the renders and source media in a review package.
type Manifest struct {
	Schema      string   `json:"schema,omitempty"`
	Destination string   `json:"destination,omitempty"`
	Renders     []Render `json:"renders"`

	BaseDir string `json:"-"`
}

// Render describes one rendered file and the source media it came from.
type Render struct {
	Label        string `json:"label,omitempty"`
	ShotName     string `json:"shot_name"`
	Version      string `json:"version"`
	StartFrame   int64  `json:"start_frame"`
	EndFrame     int64  `json:"end_frame"`
	SourceMedia  string `json:"source_media,omitempty"`
	SourceSHA256 string `json:"source_sha256,omitempty"`
	File         string `json:"file"`
	Destination  string `json:"destination,omitempty"`
}

// LoadManifest reads a strict JSON manifest and resolves all paths relative to
// the manifest file. The special path "-" reads from stdin relative to cwd.
func LoadManifest(path string) (Manifest, error) {
	var (
		reader  io.Reader
		baseDir string
	)
	if path == "-" {
		reader = os.Stdin
		cwd, err := os.Getwd()
		if err != nil {
			return Manifest{}, err
		}
		baseDir = cwd
	} else {
		file, err := os.Open(path)
		if err != nil {
			return Manifest{}, err
		}
		defer file.Close()
		reader = file
		absolute, err := filepath.Abs(path)
		if err != nil {
			return Manifest{}, err
		}
		baseDir = filepath.Dir(absolute)
	}
	return ReadManifest(reader, baseDir)
}

// ReadManifest decodes and validates a strict JSON manifest.
func ReadManifest(reader io.Reader, baseDir string) (Manifest, error) {
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()

	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return Manifest{}, errors.New("manifest contains more than one JSON value")
		}
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if strings.TrimSpace(manifest.Schema) != "" && manifest.Schema != "shotconform/v1" {
		return Manifest{}, fmt.Errorf("unsupported schema %q", manifest.Schema)
	}
	if len(manifest.Renders) == 0 {
		return Manifest{}, errors.New("manifest contains no renders")
	}

	baseDir, err := filepath.Abs(baseDir)
	if err != nil {
		return Manifest{}, err
	}
	manifest.BaseDir = baseDir
	manifest.Destination = resolvePath(baseDir, manifest.Destination)
	for index := range manifest.Renders {
		render := &manifest.Renders[index]
		render.File = resolvePath(baseDir, render.File)
		render.SourceMedia = resolvePath(baseDir, render.SourceMedia)
		render.Destination = resolvePath(baseDir, render.Destination)
	}
	return manifest, nil
}

func resolvePath(baseDir, value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value)
	}
	return filepath.Join(baseDir, value)
}
