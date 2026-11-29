package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

// CopyTask 描述一个文件到一个目标盘的拷贝单元。
type CopyTask struct {
	CardID  string
	RelPath string
	Src     string
	Dst     string
}

// CopyResult 是单个拷贝单元的校验结果。
type CopyResult struct {
	CardID      string `json:"card_id"`
	Disk        string `json:"disk"`
	RelPath     string `json:"rel_path"`
	Status      string `json:"status"`
	Detail      string `json:"detail,omitempty"`
	SHA256      string `json:"sha256,omitempty"`
	Length      int64  `json:"length"`
	Quarantined bool   `json:"quarantined,omitempty"`
}

// CopyOptions 控制并行拷贝。
type CopyOptions struct {
	SectorSize    int
	Workers       int
	QuarantineDir string
}

// PlanCopyTasks 为 三张卡 × 两个盘 生成全部拷贝任务。
func PlanCopyTasks(cards []*Manifest, diskRoots map[string]string) []CopyTask {
	var tasks []CopyTask
	for _, c := range cards {
		for disk, root := range diskRoots {
			_ = disk
			for _, r := range c.Records {
				src := filepath.Join(c.Root, filepath.FromSlash(r.RelPath))
				dst := filepath.Join(root, c.CardID, filepath.FromSlash(r.RelPath))
				tasks = append(tasks, CopyTask{
					CardID:  c.CardID,
					RelPath: r.RelPath,
					Src:     src,
					Dst:     dst,
				})
			}
		}
	}
	return tasks
}

// RunParallelCopy 以有界 worker 池并行执行拷贝，逐文件哈希复核。
func RunParallelCopy(tasks []CopyTask, opts CopyOptions) []CopyResult {
	if opts.SectorSize <= 0 {
		opts.SectorSize = DefaultSectorSize
	}
	if opts.Workers <= 0 {
		opts.Workers = 6
	}
	results := make([]CopyResult, len(tasks))
	sem := make(chan struct{}, opts.Workers)
	var wg sync.WaitGroup
	for i, t := range tasks {
		wg.Add(1)
		sem <- struct{}{}
		go func(idx int, t CopyTask) {
			defer wg.Done()
			defer func() { <-sem }()
			results[idx] = copyOne(t, opts)
		}(i, t)
	}
	wg.Wait()
	return results
}

func copyOne(t CopyTask, opts CopyOptions) CopyResult {
	res := CopyResult{CardID: t.CardID, RelPath: t.RelPath}
	if err := os.MkdirAll(filepath.Dir(t.Dst), 0o755); err != nil {
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}
	src, err := os.Open(t.Src)
	if err != nil {
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}
	defer src.Close()

	tmp := t.Dst + ".part"
	dst, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}
	h := sha256.New()
	buf := make([]byte, opts.SectorSize)
	n, err := io.CopyBuffer(io.MultiWriter(dst, h), src, buf)
	if err != nil {
		dst.Close()
		os.Remove(tmp)
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}
	if err := dst.Close(); err != nil {
		os.Remove(tmp)
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}

	// 立即重读目标文件独立复核哈希，防止写入侧静默截断。
	verifySum, sec, err := HashFile(tmp, opts.SectorSize)
	if err != nil {
		os.Remove(tmp)
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		return res
	}
	want := hex.EncodeToString(h.Sum(nil))
	if verifySum != want || sec.ContentLength != n {
		res.Status = StatusTruncated
		res.Detail = fmt.Sprintf("写入后复核失败 want=%s got=%s", want, verifySum)
		if opts.QuarantineDir != "" {
			if qp, qErr := quarantinePartial(opts.QuarantineDir, t, tmp); qErr == nil {
				res.Quarantined = true
				res.Detail += "；已隔离至 " + qp
			}
		} else {
			os.Remove(tmp)
		}
		return res
	}
	if err := os.Rename(tmp, t.Dst); err != nil {
		res.Status = StatusCorrupt
		res.Detail = err.Error()
		os.Remove(tmp)
		return res
	}
	res.Status = StatusOK
	res.SHA256 = verifySum
	res.Length = n
	return res
}

func quarantinePartial(dir string, t CopyTask, tmp string) (string, error) {
	dst := filepath.Join(dir, "copy-failed", t.CardID, filepath.FromSlash(t.RelPath))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	dst = uniquePath(dst)
	if err := moveFile(tmp, dst); err != nil {
		return "", err
	}
	return dst, nil
}
