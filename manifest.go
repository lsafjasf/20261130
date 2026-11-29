package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
)

// FileRecord 是三方清单中单文件的一条对账基准。
// 刻意不含任何时间字段：版本裁决只允许依据内容哈希与结构校验。
type FileRecord struct {
	CardID        string `json:"card_id"`
	RelPath       string `json:"rel_path"`
	ContentLength int64  `json:"content_length"`
	SectorSize    int    `json:"sector_size"`
	ReadCount     int    `json:"read_count"`
	SectorReadLen int64  `json:"sector_read_len"`
	MediaKind     string `json:"media_kind"`
	MediaValid    bool   `json:"media_valid"`
	MediaError    string `json:"media_error,omitempty"`
	SHA256        string `json:"sha256"`
}

// Manifest 是一个卷（存储卡或目标盘）的完整清单与汇总。
type Manifest struct {
	Volume     string       `json:"volume"`      // 卷角色：card/disk-a/disk-b
	Root       string       `json:"root"`        // 扫描根目录
	CardID     string       `json:"card_id"`     // 该卷归属的卡号
	TotalBytes int64        `json:"total_bytes"` // 目录大小（仅作汇总，不参与裁决）
	FileCount  int          `json:"file_count"`
	Records    []FileRecord `json:"records"`
}

// ScanOptions 控制扫描行为。
type ScanOptions struct {
	Volume     string
	Root       string
	CardID     string
	SectorSize int
	Workers    int
}

// BuildManifest 并发扫描一个卷，对每个文件做扇区哈希与媒体结构校验。
func BuildManifest(opts ScanOptions) (*Manifest, error) {
	if opts.SectorSize <= 0 {
		opts.SectorSize = DefaultSectorSize
	}
	if opts.Workers <= 0 {
		opts.Workers = 4
	}
	info, err := os.Stat(opts.Root)
	if err != nil {
		return nil, fmt.Errorf("stat volume root %q: %w", opts.Root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("volume root %q 不是目录", opts.Root)
	}

	type job struct{ abs, rel string }
	var jobs []job
	err = filepath.WalkDir(opts.Root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		rel, relErr := filepath.Rel(opts.Root, path)
		if relErr != nil {
			return relErr
		}
		jobs = append(jobs, job{path, filepath.ToSlash(rel)})
		return nil
	})
	if err != nil {
		return nil, err
	}

	records := make([]FileRecord, len(jobs))
	sem := make(chan struct{}, opts.Workers)
	var wg sync.WaitGroup
	var firstErr error
	var errMu sync.Mutex

	for i, j := range jobs {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, j job) {
			defer wg.Done()
			defer func() { <-sem }()
			rec, recErr := scanFile(opts, j.abs, j.rel)
			if recErr != nil {
				errMu.Lock()
				if firstErr == nil {
					firstErr = recErr
				}
				errMu.Unlock()
				return
			}
			records[idx] = rec
		}(i, j)
	}
	wg.Wait()
	if firstErr != nil {
		return nil, firstErr
	}

	sort.Slice(records, func(a, b int) bool { return records[a].RelPath < records[b].RelPath })
	m := &Manifest{
		Volume:    opts.Volume,
		Root:      opts.Root,
		CardID:    opts.CardID,
		FileCount: len(records),
		Records:   records,
	}
	for _, r := range records {
		m.TotalBytes += r.ContentLength
	}
	return m, nil
}

func scanFile(opts ScanOptions, abs, rel string) (FileRecord, error) {
	sum, sec, err := HashFile(abs, opts.SectorSize)
	if err != nil {
		return FileRecord{}, fmt.Errorf("hash %q: %w", rel, err)
	}
	head := make([]byte, 4096)
	f, err := os.Open(abs)
	if err != nil {
		return FileRecord{}, err
	}
	headN, _ := f.Read(head)
	f.Close()
	kind := SniffMedia(head[:headN])
	mediaErr := ""
	valid := true
	if kind != MediaNone {
		if vErr := ValidateMedia(abs, kind); vErr != nil {
			valid = false
			mediaErr = vErr.Error()
		}
	}
	return FileRecord{
		CardID:        opts.CardID,
		RelPath:       rel,
		ContentLength: sec.ContentLength,
		SectorSize:    sec.SectorSize,
		ReadCount:     sec.ReadCount,
		SectorReadLen: sec.SectorReadLen,
		MediaKind:     string(kind),
		MediaValid:    valid,
		MediaError:    mediaErr,
		SHA256:        sum,
	}, nil
}

// WriteManifest 将清单以缩进 JSON 落盘。
func WriteManifest(path string, m *Manifest) error {
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// ReadManifest 读取清单文件。
func ReadManifest(path string) (*Manifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return &m, nil
}
