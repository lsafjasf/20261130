package mhl

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

type expectedRecord struct {
	size    *int64
	hashes  []Hash
	sources []string
	sig     string
}

type expectedIndex struct {
	byPath     map[string][]expectedRecord
	paths      []string
	rawEntries int
	rawLinks   int
}

func buildExpectedIndex(manifests []ManifestFile) expectedIndex {
	index := expectedIndex{byPath: make(map[string][]expectedRecord)}
	perPath := make(map[string]map[string]int)
	sourceSets := make(map[string]map[string]map[string]struct{})
	latestManifest := make(map[string]int)

	for manifestIndex, manifest := range manifests {
		for _, entry := range manifest.Entries {
			index.rawEntries++
			linkCount := len(entry.Hashes)
			if linkCount == 0 {
				linkCount = 1
			}
			index.rawLinks += linkCount

			if previous, exists := latestManifest[entry.RelativePath]; !exists || manifestIndex > previous {
				latestManifest[entry.RelativePath] = manifestIndex
				perPath[entry.RelativePath] = make(map[string]int)
				sourceSets[entry.RelativePath] = make(map[string]map[string]struct{})
				index.byPath[entry.RelativePath] = nil
			}
			sig := entrySignature(entry)
			if perPath[entry.RelativePath] == nil {
				perPath[entry.RelativePath] = make(map[string]int)
				sourceSets[entry.RelativePath] = make(map[string]map[string]struct{})
			}
			position, exists := perPath[entry.RelativePath][sig]
			if !exists {
				position = len(index.byPath[entry.RelativePath])
				perPath[entry.RelativePath][sig] = position
				index.byPath[entry.RelativePath] = append(index.byPath[entry.RelativePath], expectedRecord{
					size:   cloneInt64(entry.Size),
					hashes: sortedHashes(entry.Hashes),
					sig:    sig,
				})
				sourceSets[entry.RelativePath][sig] = make(map[string]struct{})
			}
			sourceSets[entry.RelativePath][sig][entry.Source] = struct{}{}
		}
	}

	for path, records := range index.byPath {
		index.paths = append(index.paths, path)
		for i := range records {
			for source := range sourceSets[path][records[i].sig] {
				records[i].sources = append(records[i].sources, source)
			}
			sort.Strings(records[i].sources)
		}
		sort.Slice(records, func(i, j int) bool {
			return records[i].sig < records[j].sig
		})
	}
	sort.Strings(index.paths)
	return index
}

func entrySignature(entry Entry) string {
	var b strings.Builder
	if entry.Size == nil {
		b.WriteString("size=?")
	} else {
		b.WriteString("size=")
		b.WriteString(strconv.FormatInt(*entry.Size, 10))
	}
	for _, hash := range sortedHashes(entry.Hashes) {
		b.WriteString("|")
		b.WriteString(hash.Algorithm)
		b.WriteString("=")
		b.WriteString(hash.Value)
		if hash.Action != "" {
			b.WriteString("/")
			b.WriteString(hash.Action)
		}
	}
	return b.String()
}

func sortedHashes(hashes []Hash) []Hash {
	result := append([]Hash(nil), hashes...)
	sort.Slice(result, func(i, j int) bool {
		if result[i].Algorithm != result[j].Algorithm {
			return result[i].Algorithm < result[j].Algorithm
		}
		if result[i].Value != result[j].Value {
			return result[i].Value < result[j].Value
		}
		return result[i].Action < result[j].Action
	})
	return result
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func snapshotFromExpected(record expectedRecord) Snapshot {
	snapshot := Snapshot{
		Size:    cloneInt64(record.size),
		Hashes:  append([]Hash(nil), record.hashes...),
		Sources: append([]string(nil), record.sources...),
	}
	for _, hash := range record.hashes {
		if hash.Algorithm == "sha256" {
			snapshot.SHA256 = hash.Value
			break
		}
	}
	return snapshot
}

func snapshotFromActual(file FileRecord) Snapshot {
	size := file.Size
	snapshot := Snapshot{
		Size:   &size,
		SHA256: file.SHA256,
		Error:  file.Error,
	}
	algorithms := make([]string, 0, len(file.Hashes))
	for algorithm := range file.Hashes {
		algorithms = append(algorithms, algorithm)
	}
	sort.Strings(algorithms)
	for _, algorithm := range algorithms {
		snapshot.Hashes = append(snapshot.Hashes, Hash{
			Algorithm: algorithm,
			Value:     file.Hashes[algorithm],
		})
	}
	return snapshot
}

func expectedSnapshots(records []expectedRecord) []Snapshot {
	snapshots := make([]Snapshot, 0, len(records))
	for _, record := range records {
		snapshots = append(snapshots, snapshotFromExpected(record))
	}
	sort.SliceStable(snapshots, func(i, j int) bool {
		a, b := snapshots[i], snapshots[j]
		if a.SHA256 != b.SHA256 {
			return a.SHA256 < b.SHA256
		}
		if a.Size == nil || b.Size == nil {
			return a.Size != nil
		}
		return *a.Size < *b.Size
	})
	return snapshots
}

func algorithmsFor(index expectedIndex, additional []string) []string {
	supported := supportedHashAlgorithms()
	seen := map[string]struct{}{"sha256": {}}
	for _, path := range index.paths {
		for _, record := range index.byPath[path] {
			for _, hash := range record.hashes {
				if _, ok := supported[hash.Algorithm]; ok {
					seen[hash.Algorithm] = struct{}{}
				}
			}
		}
	}
	for _, value := range additional {
		algorithm := canonicalAlgorithm(value)
		if _, ok := supported[algorithm]; ok {
			seen[algorithm] = struct{}{}
		}
	}
	algorithms := make([]string, 0, len(seen))
	for algorithm := range seen {
		algorithms = append(algorithms, algorithm)
	}
	sort.Strings(algorithms)
	return algorithms
}

func manifestExclusions(copyRoot string, manifests []ManifestFile) []string {
	rootAbs, err := filepath.Abs(copyRoot)
	if err != nil {
		return nil
	}
	seen := make(map[string]struct{})
	for _, manifest := range manifests {
		manifestAbs, err := filepath.Abs(manifest.Source)
		if err != nil {
			continue
		}
		relative, err := filepath.Rel(rootAbs, manifestAbs)
		if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
			continue
		}
		relative = normalizeRelativePath(relative)
		if relative != "" {
			seen[relative] = struct{}{}
		}
	}
	result := make([]string, 0, len(seen))
	for value := range seen {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func caseCollisions(expected expectedIndex, actual []FileRecord) []CaseCollision {
	type group struct {
		paths    map[string]struct{}
		manifest map[string]struct{}
		copy     map[string]struct{}
	}
	groups := make(map[string]*group)
	get := func(folded string) *group {
		g := groups[folded]
		if g == nil {
			g = &group{
				paths:    make(map[string]struct{}),
				manifest: make(map[string]struct{}),
				copy:     make(map[string]struct{}),
			}
			groups[folded] = g
		}
		return g
	}
	for _, value := range expected.paths {
		g := get(foldPath(value))
		g.paths[value] = struct{}{}
		g.manifest[value] = struct{}{}
	}
	for _, file := range actual {
		g := get(foldPath(file.RelativePath))
		g.paths[file.RelativePath] = struct{}{}
		g.copy[file.RelativePath] = struct{}{}
	}

	var collisions []CaseCollision
	for folded, g := range groups {
		if len(g.paths) < 2 {
			continue
		}
		collision := CaseCollision{FoldedPath: folded}
		for value := range g.paths {
			collision.Paths = append(collision.Paths, value)
		}
		for value := range g.manifest {
			collision.ManifestPaths = append(collision.ManifestPaths, value)
		}
		for value := range g.copy {
			collision.CopyPaths = append(collision.CopyPaths, value)
		}
		sort.Strings(collision.Paths)
		sort.Strings(collision.ManifestPaths)
		sort.Strings(collision.CopyPaths)
		collisions = append(collisions, collision)
	}
	sort.Slice(collisions, func(i, j int) bool {
		return collisions[i].FoldedPath < collisions[j].FoldedPath
	})
	return collisions
}

func caseAliases(value string, candidates []string) []string {
	folded := foldPath(value)
	var aliases []string
	for _, candidate := range candidates {
		if candidate != value && foldPath(candidate) == folded {
			aliases = append(aliases, candidate)
		}
	}
	sort.Strings(aliases)
	return aliases
}
