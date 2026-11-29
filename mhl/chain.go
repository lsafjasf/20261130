package mhl

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// TransferRecord is one idempotent link in a reconstructed transfer chain.
// SHA256 is populated when that link is a SHA-256 digest. Digest is the value
// for Algorithm, which lets non-SHA-256 MHL records remain representable.
type TransferRecord struct {
	Algorithm    string   `json:"algorithm"`
	Size         int64    `json:"size"`
	RelativePath string   `json:"relativePath"`
	SHA256       string   `json:"sha256,omitempty"`
	Digest       string   `json:"digest,omitempty"`
	Occurrences  int      `json:"occurrences"`
	Sources      []string `json:"sources,omitempty"`
}

// Chain is a deterministic, de-duplicated view of one or more MHL manifests.
type Chain struct {
	RootPath  string           `json:"rootPath,omitempty"`
	Manifests []ManifestFile   `json:"manifests"`
	Links     []TransferRecord `json:"links"`
	Warnings  []string         `json:"warnings,omitempty"`
}

// LoadOptions controls manifest chain loading.
type LoadOptions struct {
	FollowReferences bool
}

// LoadChain loads a manifest file or every .mhl/.ascmhl file below a
// directory. Referenced manifests are followed by default.
func LoadChain(ctx context.Context, source string) (*Chain, error) {
	return LoadChainWithOptions(ctx, source, LoadOptions{FollowReferences: true})
}

// LoadChainWithOptions is LoadChain with explicit options.
func LoadChainWithOptions(ctx context.Context, source string, opts LoadOptions) (*Chain, error) {
	info, err := os.Stat(source)
	if err != nil {
		return nil, fmt.Errorf("inspect manifest source: %w", err)
	}

	var initial []string
	if info.IsDir() {
		initial, err = DiscoverManifestFiles(source)
		if err != nil {
			return nil, err
		}
		if len(initial) == 0 {
			return nil, fmt.Errorf("no .mhl or .ascmhl files found under %s", source)
		}
	} else {
		initial = []string{source}
	}
	chainRoot, err := historyRootForSource(source, info.IsDir())
	if err != nil {
		return nil, err
	}

	type queuedManifest struct {
		filename string
	}
	queue := make([]queuedManifest, 0, len(initial))
	for _, filename := range initial {
		queue = append(queue, queuedManifest{filename: filename})
	}

	loaded := make(map[string]ManifestFile)
	warnings := make(map[string]struct{})
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		item := queue[0]
		queue = queue[1:]

		key, err := canonicalFileKey(item.filename)
		if err != nil {
			return nil, err
		}
		if _, exists := loaded[key]; exists {
			continue
		}

		manifest, err := ParseManifestFile(item.filename)
		if err != nil {
			return nil, err
		}
		manifest.HistoryRoot, err = historyRootForManifest(item.filename)
		if err != nil {
			return nil, err
		}
		loaded[key] = manifest
		if !opts.FollowReferences {
			continue
		}

		for _, reference := range manifest.References {
			resolved, err := resolveReference(manifest.Source, reference)
			if err != nil {
				return nil, fmt.Errorf("%s: reference %q: %w", manifest.Source, reference, err)
			}
			if _, err := os.Stat(resolved); err != nil {
				if os.IsNotExist(err) {
					warnings[fmt.Sprintf(
						"%s: referenced manifest not found: %s",
						manifest.Source, resolved,
					)] = struct{}{}
					continue
				}
				return nil, fmt.Errorf("inspect referenced manifest %s: %w", resolved, err)
			}
			queue = append(queue, queuedManifest{filename: resolved})
		}
	}

	chain := &Chain{RootPath: chainRoot}
	for _, manifest := range loaded {
		chain.Manifests = append(chain.Manifests, manifest)
	}
	sort.Slice(chain.Manifests, func(i, j int) bool {
		return chain.Manifests[i].Source < chain.Manifests[j].Source
	})
	for warning := range warnings {
		chain.Warnings = append(chain.Warnings, warning)
	}
	sort.Strings(chain.Warnings)
	rebaseManifestPaths(chain.RootPath, chain.Manifests)
	chain.Links = BuildTransferChain(chain.Manifests)
	return chain, nil
}

func historyRootForSource(source string, isDir bool) (string, error) {
	absolute, err := filepath.Abs(source)
	if err != nil {
		return "", fmt.Errorf("resolve manifest root: %w", err)
	}
	absolute = filepath.Clean(absolute)
	if !isDir {
		return historyRootForManifest(absolute)
	}
	switch strings.ToLower(filepath.Base(absolute)) {
	case "ascmhl", "asc-mhl", ".ascmhl":
		return filepath.Dir(absolute), nil
	default:
		return absolute, nil
	}
}

func historyRootForManifest(filename string) (string, error) {
	absolute, err := filepath.Abs(filename)
	if err != nil {
		return "", fmt.Errorf("resolve manifest path: %w", err)
	}
	directory := filepath.Dir(filepath.Clean(absolute))
	switch strings.ToLower(filepath.Base(directory)) {
	case "ascmhl", "asc-mhl", ".ascmhl":
		return filepath.Dir(directory), nil
	default:
		return directory, nil
	}
}

func rebaseManifestPaths(chainRoot string, manifests []ManifestFile) {
	for i := range manifests {
		historyRoot := manifests[i].HistoryRoot
		if historyRoot == "" {
			continue
		}
		prefix, err := filepath.Rel(chainRoot, historyRoot)
		if err != nil || prefix == "." {
			continue
		}
		if prefix == ".." || strings.HasPrefix(prefix, ".."+string(filepath.Separator)) {
			continue
		}
		prefix = normalizeRelativePath(prefix)
		for j := range manifests[i].Entries {
			entry := &manifests[i].Entries[j]
			entry.RelativePath = normalizeRelativePath(prefix + "/" + entry.RelativePath)
			if entry.PreviousPath != "" {
				entry.PreviousPath = normalizeRelativePath(prefix + "/" + entry.PreviousPath)
			}
		}
	}
}

// DiscoverManifestFiles returns .mhl and .ascmhl files in lexical order.
func DiscoverManifestFiles(root string) ([]string, error) {
	var files []string
	err := filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		base := entry.Name()
		if strings.HasPrefix(base, "._") {
			return nil
		}
		switch strings.ToLower(filepath.Ext(base)) {
		case ".mhl", ".ascmhl":
			files = append(files, filename)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover manifests under %s: %w", root, err)
	}
	sort.Strings(files)
	return files, nil
}

func canonicalFileKey(filename string) (string, error) {
	absolute, err := filepath.Abs(filename)
	if err != nil {
		return "", fmt.Errorf("resolve manifest path %s: %w", filename, err)
	}
	return filepath.Clean(absolute), nil
}

func resolveReference(manifestSource, reference string) (string, error) {
	if err := validateRelativePath(reference); err != nil {
		return "", err
	}
	manifestDir := filepath.Dir(manifestSource)
	base := manifestDir
	switch strings.ToLower(filepath.Base(manifestDir)) {
	case "ascmhl", "asc-mhl", ".ascmhl":
		base = filepath.Dir(manifestDir)
	}
	candidate := filepath.Clean(filepath.Join(base, filepath.FromSlash(reference)))
	relative, err := filepath.Rel(base, candidate)
	if err != nil {
		return "", err
	}
	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("reference escapes manifest root")
	}
	return candidate, nil
}

// BuildTransferChain de-duplicates records by algorithm, size, exact relative
// path, and digest. Case is deliberately preserved, so paths that differ only
// by case remain distinct.
func BuildTransferChain(manifests []ManifestFile) []TransferRecord {
	type key struct {
		algorithm string
		size      int64
		path      string
		digest    string
	}
	type aggregate struct {
		record  TransferRecord
		sources map[string]struct{}
	}

	records := make(map[key]*aggregate)
	add := func(entry Entry, algorithm, digest string) {
		size := int64(-1)
		if entry.Size != nil {
			size = *entry.Size
		}
		k := key{algorithm: algorithm, size: size, path: entry.RelativePath, digest: digest}
		agg := records[k]
		if agg == nil {
			agg = &aggregate{
				record: TransferRecord{
					Algorithm:    algorithm,
					Size:         size,
					RelativePath: entry.RelativePath,
					Digest:       digest,
				},
				sources: make(map[string]struct{}),
			}
			if algorithm == "sha256" {
				agg.record.SHA256 = digest
			}
			records[k] = agg
		}
		agg.record.Occurrences++
		agg.sources[entry.Source] = struct{}{}
	}

	for _, manifest := range manifests {
		for _, entry := range manifest.Entries {
			if len(entry.Hashes) == 0 {
				add(entry, "", "")
				continue
			}
			for _, hash := range entry.Hashes {
				add(entry, hash.Algorithm, hash.Value)
			}
		}
	}

	links := make([]TransferRecord, 0, len(records))
	for _, agg := range records {
		for source := range agg.sources {
			agg.record.Sources = append(agg.record.Sources, source)
		}
		sort.Strings(agg.record.Sources)
		links = append(links, agg.record)
	}
	sort.Slice(links, func(i, j int) bool {
		a, b := links[i], links[j]
		if a.RelativePath != b.RelativePath {
			return a.RelativePath < b.RelativePath
		}
		if a.Size != b.Size {
			return a.Size < b.Size
		}
		if a.Algorithm != b.Algorithm {
			return a.Algorithm < b.Algorithm
		}
		return a.Digest < b.Digest
	})
	return links
}
