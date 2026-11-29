package media

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func osStat(path string) (os.FileInfo, error) { return os.Stat(path) }

// assignTargetNames builds deterministic migration names and resolves every
// collision through longer hash prefixes, never random suffixes.
func assignTargetNames(records []*Record, opts Options) {
	dest := opts.Destination
	if dest == "" {
		dest = "migrated"
	}

	// Extend short hashes while two distinct full digests share a prefix.
	prefixLen := opts.ShortHash
	if prefixLen <= 0 {
		prefixLen = 8
	}
	for {
		collided := false
		seen := map[string]string{}
		for _, r := range records {
			short := ShortHash(r.SHA256, prefixLen)
			if other, ok := seen[short]; ok && other != r.SHA256 {
				collided = true
			}
			seen[short] = r.SHA256
		}
		if !collided {
			break
		}
		next := Lengthen(prefixLen)
		if next == prefixLen {
			break
		}
		prefixLen = next
	}
	for _, r := range records {
		r.Hash8 = ShortHash(r.SHA256, prefixLen)
	}

	for _, r := range records {
		base := strings.Join([]string{
			r.ShootDate.Value,
			sanitizeToken(r.Serial.Value),
			compactTimecode(r.Timecode.Value),
			r.Hash8,
		}, "_")
		ext := strings.ToLower(filepath.Ext(r.SourcePath))
		r.TargetName = base + ext
		r.TargetPath = filepath.Join(dest, r.ShootDate.Value, r.TargetName)
	}

	// Deterministic de-collision if full evidence still collides: append the
	// next longer hash prefix marker, never a random value.
	nameOwners := map[string]int{}
	hashOwners := map[string]int{}
	for i, r := range records {
		if owner, sameHash := hashOwners[r.SHA256]; sameHash {
			// Byte-identical content: one canonical slot, dedupe handles the rest.
			r.TargetName = records[owner].TargetName
			r.TargetPath = records[owner].TargetPath
			continue
		}
		hashOwners[r.SHA256] = i
		if owner, ok := nameOwners[r.TargetName]; ok && records[owner].SHA256 != r.SHA256 {
			r.TargetName = expandName(r, prefixLen)
			r.TargetPath = filepath.Join(dest, r.ShootDate.Value, r.TargetName)
			if _, still := nameOwners[r.TargetName]; still {
				r.TargetName = expandName(r, 32)
				r.TargetPath = filepath.Join(dest, r.ShootDate.Value, r.TargetName)
			}
		}
		nameOwners[r.TargetName] = i
	}
}

func expandName(r *Record, prefixLen int) string {
	next := Lengthen(prefixLen)
	ext := strings.ToLower(filepath.Ext(r.SourcePath))
	base := strings.Join([]string{
		r.ShootDate.Value,
		sanitizeToken(r.Serial.Value),
		compactTimecode(r.Timecode.Value),
		ShortHash(r.SHA256, next),
	}, "_")
	return base + ext
}

// detectConflicts classifies every risk so the operator sees why two clips
// that used to overwrite each other now get distinct slots.
func detectConflicts(records []*Record) {
	originalName := map[string][]*Record{}
	identity := map[string][]*Record{}
	targetName := map[string][]*Record{}
	exactHash := map[string][]*Record{}

	for _, r := range records {
		key := strings.ToLower(filepath.Base(r.SourcePath))
		originalName[key] = append(originalName[key], r)
		identity[r.IdentityKey] = append(identity[r.IdentityKey], r)
		targetName[r.TargetName] = append(targetName[r.TargetName], r)
		exactHash[r.SHA256] = append(exactHash[r.SHA256], r)

		missing := 0
		for _, f := range []Field{r.Serial, r.ShootDate, r.Timecode} {
			if f.Source == SrcMissing {
				missing++
			}
		}
		if missing > 0 {
			r.Conflicts = append(r.Conflicts, Conflict{
				Kind: KindWeakIdentity,
				Description: fmt.Sprintf(
					"%d of 3 descriptive fields missing; identity relies more heavily on SHA-256", missing),
				Resolution: "keep hash-based name; enrich sidecars before purging originals",
			})
		}
	}

	for _, group := range originalName {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool { return group[i].RelPath < group[j].RelPath })
		for i, r := range group {
			for _, other := range group {
				if other == r {
					continue
				}
				r.Conflicts = append(r.Conflicts, Conflict{
					Kind:        KindOriginalNameCollision,
					OtherPath:   other.RelPath,
					Description: "same original file name across distinct paths (battery-reset clip numbering pattern)",
					Resolution:  "migrated to deterministic serial/date/timecode/hash name",
				})
			}
			_ = i
		}
	}

	for digest, group := range exactHash {
		if len(group) < 2 {
			continue
		}
		_ = digest
		sort.Slice(group, func(i, j int) bool { return group[i].RelPath < group[j].RelPath })
		keep := group[0]
		for _, r := range group[1:] {
			r.Conflicts = append(r.Conflicts, Conflict{
				Kind:        KindExactDuplicate,
				OtherPath:   keep.RelPath,
				Description: "byte-identical content (same SHA-256); safe to deduplicate",
				Resolution:  "plan marks no-op copy; retain one canonical copy",
			})
		}
	}

	for _, group := range identity {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool { return group[i].RelPath < group[j].RelPath })
		for _, r := range group {
			for _, other := range group {
				if other == r {
					continue
				}
				r.Conflicts = append(r.Conflicts, Conflict{
					Kind:        KindIdentityCollision,
					OtherPath:   other.RelPath,
					Description: "serial+date+timecode+hash identity repeats; timecode may restart at midnight or after battery swap",
					Resolution:  "distinct hash prefix slot assigned; verify start timecode on camera rolls",
				})
			}
		}
	}

	for _, group := range targetName {
		if len(group) < 2 {
			continue
		}
		distinctHashes := map[string]bool{}
		for _, r := range group {
			distinctHashes[r.SHA256] = true
		}
		if len(distinctHashes) == 1 {
			continue // exact duplicates share the canonical slot by design
		}
		sort.Slice(group, func(i, j int) bool { return group[i].RelPath < group[j].RelPath })
		for _, r := range group {
			for _, other := range group {
				if other == r {
					continue
				}
				r.Conflicts = append(r.Conflicts, Conflict{
					Kind:        KindTargetNameCollision,
					OtherPath:   other.RelPath,
					Description: "migration slot still collides after hash extension",
					Resolution:  "full SHA-256 fallback name required; do not overwrite",
				})
			}
		}
	}
}

// HasBlockingConflict reports conflicts that must stop an apply run.
func HasBlockingConflict(r *Record) bool {
	for _, c := range r.Conflicts {
		if c.Kind == KindTargetNameCollision {
			return true
		}
	}
	return false
}
