// Package report renders migration manifests and conflict ledgers.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"clipid/internal/media"
)

// Manifest is the on-disk identity ledger for one offline volume.
type Manifest struct {
	Tool        string          `json:"tool"`
	Schema      int             `json:"schemaVersion"`
	Roots       []string        `json:"roots"`
	Destination string          `json:"destination"`
	ClipCount   int             `json:"clipCount"`
	Records     []*media.Record `json:"records"`
	Summary     Summary         `json:"summary"`
}

// Summary aggregates conflict counts by kind.
type Summary struct {
	Clips                  int `json:"clips"`
	ExactDuplicates        int `json:"exactDuplicates"`
	OriginalNameCollisions int `json:"originalNameCollisions"`
	IdentityCollisions     int `json:"identityCollisions"`
	TargetNameCollisions   int `json:"targetNameCollisions"`
	WeakIdentities         int `json:"weakIdentities"`
}

// BuildManifest assembles the manifest and its summary.
func BuildManifest(roots []string, dest string, records []*media.Record) Manifest {
	m := Manifest{
		Tool:        "clipid",
		Schema:      1,
		Roots:       roots,
		Destination: dest,
		ClipCount:   len(records),
		Records:     records,
	}
	counts := map[string]int{}
	dupHashes := map[string]bool{}
	for _, r := range records {
		for _, c := range r.Conflicts {
			counts[c.Kind]++
			if c.Kind == media.KindExactDuplicate && !dupHashes[r.SHA256] {
				dupHashes[r.SHA256] = true
				m.Summary.ExactDuplicates++
			}
		}
	}
	m.Summary.Clips = len(records)
	m.Summary.OriginalNameCollisions = counts[media.KindOriginalNameCollision]
	m.Summary.IdentityCollisions = counts[media.KindIdentityCollision]
	m.Summary.TargetNameCollisions = counts[media.KindTargetNameCollision]
	m.Summary.WeakIdentities = counts[media.KindWeakIdentity]
	return m
}

// WriteJSON emits the full manifest with stable indentation.
func WriteJSON(w io.Writer, m Manifest) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}

// WriteText emits a human-readable ledger grouped by conflict kind.
func WriteText(w io.Writer, m Manifest) error {
	var b strings.Builder
	fmt.Fprintf(&b, "clipid migration ledger\n")
	fmt.Fprintf(&b, "roots: %s\n", strings.Join(m.Roots, ", "))
	fmt.Fprintf(&b, "destination: %s\n", m.Destination)
	fmt.Fprintf(&b, "clips: %d | exact duplicates: %d | weak identities: %d\n",
		m.Summary.Clips, m.Summary.ExactDuplicates, m.Summary.WeakIdentities)
	fmt.Fprintf(&b, "original-name collisions: %d | identity collisions: %d | unresolved target collisions: %d\n\n",
		m.Summary.OriginalNameCollisions, m.Summary.IdentityCollisions, m.Summary.TargetNameCollisions)

	order := []string{
		media.KindOriginalNameCollision,
		media.KindIdentityCollision,
		media.KindExactDuplicate,
		media.KindTargetNameCollision,
		media.KindWeakIdentity,
	}
	headings := map[string]string{
		media.KindOriginalNameCollision: "Original-name collisions (overwrite risk on the offline volume)",
		media.KindIdentityCollision:     "Identity collisions (same serial/date/timecode evidence)",
		media.KindExactDuplicate:        "Exact duplicates (identical SHA-256)",
		media.KindTargetNameCollision:   "Unresolved target-name collisions (blocking)",
		media.KindWeakIdentity:          "Weak identities (missing descriptive fields)",
	}
	for _, kind := range order {
		var rows []*media.Record
		for _, r := range m.Records {
			for _, c := range r.Conflicts {
				if c.Kind == kind {
					rows = append(rows, r)
					break
				}
			}
		}
		if len(rows) == 0 {
			continue
		}
		sort.Slice(rows, func(i, j int) bool { return rows[i].RelPath < rows[j].RelPath })
		fmt.Fprintf(&b, "== %s ==\n", headings[kind])
		for _, r := range rows {
			for _, c := range r.Conflicts {
				if c.Kind != kind {
					continue
				}
				fmt.Fprintf(&b, "- %s\n    -> %s\n", r.RelPath, r.TargetName)
				if c.OtherPath != "" {
					fmt.Fprintf(&b, "    other: %s\n", c.OtherPath)
				}
				fmt.Fprintf(&b, "    detail: %s\n    resolution: %s\n", c.Description, c.Resolution)
			}
		}
		b.WriteString("\n")
	}

	b.WriteString("== Migration plan ==\n")
	for _, r := range m.Records {
		fmt.Fprintf(&b, "%s -> %s\n", r.RelPath, r.TargetPath)
	}
	_, err := io.WriteString(w, b.String())
	return err
}
