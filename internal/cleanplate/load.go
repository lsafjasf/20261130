package cleanplate

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// LoadManifest reads a JSON manifest and returns its directory so relative
// frame paths can be resolved. A path of "-" reads standard input and resolves
// relative paths against the current directory.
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
