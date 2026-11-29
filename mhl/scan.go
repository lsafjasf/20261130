package mhl

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
)

// FileRecord is one regular file found in the copied tree.
type FileRecord struct {
	RelativePath string            `json:"relativePath"`
	Size         int64             `json:"size"`
	SHA256       string            `json:"sha256,omitempty"`
	Hashes       map[string]string `json:"hashes,omitempty"`
	Error        string            `json:"error,omitempty"`
}

// ScanIssue describes a path that could not be represented as a regular file.
type ScanIssue struct {
	RelativePath string `json:"relativePath"`
	Error        string `json:"error"`
}

// ScanOptions controls the copied-tree scan.
type ScanOptions struct {
	Algorithms   []string
	Workers      int
	ExcludePaths []string
}

// ScanResult is the deterministic result of scanning a copied tree.
type ScanResult struct {
	Files  []FileRecord `json:"files"`
	Issues []ScanIssue  `json:"issues,omitempty"`
}

type hashResult struct {
	file  FileRecord
	issue *ScanIssue
}

// ScanTree hashes regular files below root. SHA-256 is always computed;
// additional algorithms are computed in the same read pass when requested.
func ScanTree(ctx context.Context, root string, opts ScanOptions) (ScanResult, error) {
	info, err := os.Stat(root)
	if err != nil {
		return ScanResult{}, fmt.Errorf("inspect copy root: %w", err)
	}
	if !info.IsDir() {
		return ScanResult{}, fmt.Errorf("copy root is not a directory: %s", root)
	}

	algorithms, err := normalizeAlgorithms(opts.Algorithms)
	if err != nil {
		return ScanResult{}, err
	}
	var excluded []string
	for _, value := range opts.ExcludePaths {
		if normalized := normalizeRelativePath(value); normalized != "" {
			excluded = append(excluded, normalized)
		}
	}

	var paths []string
	var scanIssues []ScanIssue
	err = filepath.WalkDir(root, func(filename string, entry fs.DirEntry, walkErr error) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if walkErr != nil {
			scanIssues = append(scanIssues, ScanIssue{
				RelativePath: relativeToRoot(root, filename),
				Error:        walkErr.Error(),
			})
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		relative, err := filepath.Rel(root, filename)
		if err != nil {
			scanIssues = append(scanIssues, ScanIssue{RelativePath: filename, Error: err.Error()})
			return nil
		}
		relative = normalizeRelativePath(relative)
		if isExcludedPath(relative, excluded) {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			scanIssues = append(scanIssues, ScanIssue{
				RelativePath: relative,
				Error:        "symbolic link skipped",
			})
			return nil
		}
		if !entry.Type().IsRegular() {
			scanIssues = append(scanIssues, ScanIssue{
				RelativePath: relative,
				Error:        "non-regular file skipped",
			})
			return nil
		}
		paths = append(paths, filename)
		return nil
	})
	if err != nil {
		return ScanResult{}, fmt.Errorf("walk copy root: %w", err)
	}
	sort.Strings(paths)

	workers := opts.Workers
	if workers <= 0 {
		workers = runtime.GOMAXPROCS(0)
		if workers > 8 {
			workers = 8
		}
	}
	if workers > len(paths) && len(paths) > 0 {
		workers = len(paths)
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan string)
	results := make(chan hashResult)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for filename := range jobs {
				results <- hashOneFile(ctx, root, filename, algorithms)
			}
		}()
	}
	go func() {
		defer close(jobs)
		for _, filename := range paths {
			select {
			case jobs <- filename:
			case <-ctx.Done():
				return
			}
		}
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	files := make([]FileRecord, 0, len(paths))
	for result := range results {
		if result.issue != nil {
			scanIssues = append(scanIssues, *result.issue)
		}
		if result.file.RelativePath != "" {
			files = append(files, result.file)
		}
	}
	if err := ctx.Err(); err != nil {
		return ScanResult{}, err
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].RelativePath < files[j].RelativePath
	})
	sort.Slice(scanIssues, func(i, j int) bool {
		if scanIssues[i].RelativePath != scanIssues[j].RelativePath {
			return scanIssues[i].RelativePath < scanIssues[j].RelativePath
		}
		return scanIssues[i].Error < scanIssues[j].Error
	})
	return ScanResult{Files: files, Issues: scanIssues}, nil
}

func isExcludedPath(relative string, excluded []string) bool {
	for _, value := range excluded {
		if relative == value || strings.HasPrefix(relative, value+"/") {
			return true
		}
		if !strings.Contains(value, "/") {
			for _, segment := range strings.Split(relative, "/") {
				if segment == value {
					return true
				}
			}
		}
	}
	return false
}

func relativeToRoot(root, filename string) string {
	relative, err := filepath.Rel(root, filename)
	if err != nil {
		return filename
	}
	return normalizeRelativePath(relative)
}

func normalizeAlgorithms(requested []string) ([]string, error) {
	supported := supportedHashAlgorithms()
	seen := map[string]struct{}{"sha256": {}}
	for _, value := range requested {
		if strings.TrimSpace(value) == "" {
			continue
		}
		algorithm := canonicalAlgorithm(value)
		if _, ok := supported[algorithm]; !ok {
			return nil, fmt.Errorf("hash algorithm %q is not supported by the Go standard library", value)
		}
		seen[algorithm] = struct{}{}
	}
	algorithms := make([]string, 0, len(seen))
	for algorithm := range seen {
		algorithms = append(algorithms, algorithm)
	}
	sort.Strings(algorithms)
	return algorithms, nil
}

type namedHash struct {
	algorithm string
	hash      hash.Hash
}

func newNamedHashers(algorithms []string) ([]namedHash, error) {
	hashers := make([]namedHash, 0, len(algorithms))
	for _, algorithm := range algorithms {
		var h hash.Hash
		switch algorithm {
		case "md5":
			h = md5.New()
		case "sha1":
			h = sha1.New()
		case "sha256":
			h = sha256.New()
		case "sha384":
			h = sha512.New384()
		case "sha512":
			h = sha512.New()
		default:
			return nil, fmt.Errorf("unsupported hash algorithm %q", algorithm)
		}
		hashers = append(hashers, namedHash{algorithm: algorithm, hash: h})
	}
	return hashers, nil
}

func hashOneFile(ctx context.Context, root, filename string, algorithms []string) hashResult {
	relative := relativeToRoot(root, filename)
	info, err := os.Stat(filename)
	if err != nil {
		return hashResult{
			file:  FileRecord{RelativePath: relative, Error: err.Error()},
			issue: &ScanIssue{RelativePath: relative, Error: err.Error()},
		}
	}
	record := FileRecord{
		RelativePath: relative,
		Size:         info.Size(),
		Hashes:       make(map[string]string, len(algorithms)),
	}
	if err := ctx.Err(); err != nil {
		record.Error = err.Error()
		return hashResult{file: record}
	}

	file, err := os.Open(filename)
	if err != nil {
		record.Error = err.Error()
		return hashResult{
			file:  record,
			issue: &ScanIssue{RelativePath: relative, Error: err.Error()},
		}
	}
	defer file.Close()

	hashers, err := newNamedHashers(algorithms)
	if err != nil {
		record.Error = err.Error()
		return hashResult{file: record, issue: &ScanIssue{RelativePath: relative, Error: err.Error()}}
	}
	writers := make([]io.Writer, 0, len(hashers))
	for _, item := range hashers {
		writers = append(writers, item.hash)
	}
	if _, err := io.Copy(io.MultiWriter(writers...), file); err != nil {
		record.Error = err.Error()
		return hashResult{
			file:  record,
			issue: &ScanIssue{RelativePath: relative, Error: err.Error()},
		}
	}
	for _, item := range hashers {
		value := fmt.Sprintf("%x", item.hash.Sum(nil))
		record.Hashes[item.algorithm] = value
		if item.algorithm == "sha256" {
			record.SHA256 = value
		}
	}
	return hashResult{file: record}
}
