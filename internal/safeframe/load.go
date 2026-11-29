package safeframe

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LoadManifest reads a JSON manifest and returns its directory so relative
// paths can be resolved. Pass "-" to read the manifest from standard input.
func LoadManifest(path string) (Manifest, string, error) {
	var (
		reader io.Reader
		base   string
	)
	if path == "-" {
		reader = os.Stdin
		base = "."
	} else {
		file, err := os.Open(path)
		if err != nil {
			return Manifest{}, "", err
		}
		defer file.Close()
		reader = file
		absolute, err := filepath.Abs(path)
		if err != nil {
			return Manifest{}, "", err
		}
		base = filepath.Dir(absolute)
	}

	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	var manifest Manifest
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, "", fmt.Errorf("decode manifest: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Manifest{}, "", fmt.Errorf("decode manifest: trailing JSON value")
		}
		return Manifest{}, "", fmt.Errorf("decode manifest: %w", err)
	}
	return manifest, base, nil
}

// resolve joins relative media paths against the manifest directory.
func resolve(base, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}
