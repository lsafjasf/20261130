package audit

import (
	"encoding/json"
	"fmt"
	"io"
)

// ReadManifest decodes one manifest. Trailing JSON values are rejected because
// silently accepting them would make the audit non-reproducible.
func ReadManifest(r io.Reader) (*Manifest, error) {
	dec := json.NewDecoder(r)
	var m Manifest
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("parse manifest: trailing JSON value")
		}
		return nil, fmt.Errorf("parse manifest: %w", err)
	}
	return &m, nil
}
