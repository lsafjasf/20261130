package cdlscope

import (
	"encoding/json"
	"fmt"
	"io"
)

// Manifest is the JSON input for a complete assembly.
type Manifest struct {
	CDLs  []CDL  `json:"cdls"`
	Shots []Shot `json:"shots"`
}

// ReadManifest decodes and validates the manifest's CDL scopes.
func ReadManifest(reader io.Reader) (Manifest, error) {
	var manifest Manifest
	decoder := json.NewDecoder(reader)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if _, err := NewResolver(manifest.CDLs); err != nil {
		return Manifest{}, fmt.Errorf("validate manifest: %w", err)
	}
	return manifest, nil
}

// Plan resolves the manifest's shots without applying any global fallback.
func (m Manifest) Plan() (Plan, error) {
	resolver, err := NewResolver(m.CDLs)
	if err != nil {
		return Plan{}, err
	}
	return resolver.Plan(m.Shots), nil
}
