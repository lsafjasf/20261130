package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// 裁决状态。任何状态都不参考文件时间。
const (
	StatusOK                 = "ok"                   // 哈希一致且媒体结构完整
	StatusTruncated          = "truncated"            // 副本边界被截断
	StatusCorrupt            = "corrupt"              // 长度相同但哈希不同/结构损坏
	StatusMissing            = "missing"              // 目标盘缺少该文件
	StatusExtra              = "extra"                // 目标盘多出卡上不存在的文件
	StatusSourceMediaInvalid = "source_media_invalid" // 源卡自身媒体结构异常
	StatusMediaUnchecked     = "media_unchecked"      // 非已知媒体，仅完成哈希校验
)

// FileVerdict 是单文件在单个目标盘上的对账结论。
type FileVerdict struct {
	CardID         string `json:"card_id"`
	Disk           string `json:"disk"`
	RelPath        string `json:"rel_path"`
	Status         string `json:"status"`
	Detail         string `json:"detail,omitempty"`
	CardLength     int64  `json:"card_length"`
	DiskLength     int64  `json:"disk_length,omitempty"`
	CardSHA        string `json:"card_sha"`
	DiskSHA        string `json:"disk_sha,omitempty"`
	MediaChecked   bool   `json:"media_checked"`
	Quarantined    bool   `json:"quarantined,omitempty"`
	QuarantinePath string `json:"quarantine_path,omitempty"`
}

// ReconcileReport 是全量三方对账报告，不含任何时间字段。
type ReconcileReport struct {
	SectorSize int            `json:"sector_size"`
	Cards      []string       `json:"cards"`
	Disks      []string       `json:"disks"`
	Summary    map[string]int `json:"summary"`
	Verdicts   []FileVerdict  `json:"verdicts"`
}

// ReconcileOptions 控制对账与隔离行为。
type ReconcileOptions struct {
	QuarantineDir   string // 非空时移动 truncated/corrupt 副本
	QuarantineExtra bool   // 同时隔离 extra 文件
	DryRun          bool   // 只报告不移动
}

type diskIndex struct {
	disk    string
	root    string
	byKey   map[string]FileRecord // key: cardID|relPath
	cardSet map[string]bool
}

func recordKey(cardID, rel string) string { return cardID + "|" + rel }

// Reconcile 以三张卡的清单为权威基准，对每个目标盘逐文件对账。
func Reconcile(cards, disks []*Manifest, opts ReconcileOptions) (*ReconcileReport, error) {
	cardIDs := make([]string, 0, len(cards))
	cardMap := make(map[string]*Manifest)
	for _, c := range cards {
		cardMap[c.CardID] = c
		cardIDs = append(cardIDs, c.CardID)
	}
	sort.Strings(cardIDs)

	indexes := make([]diskIndex, 0, len(disks))
	diskNames := make([]string, 0, len(disks))
	for _, d := range disks {
		idx := diskIndex{
			disk:    d.Volume,
			root:    d.Root,
			byKey:   map[string]FileRecord{},
			cardSet: map[string]bool{},
		}
		for _, r := range d.Records {
			idx.byKey[recordKey(r.CardID, r.RelPath)] = r
			idx.cardSet[r.CardID] = true
		}
		indexes = append(indexes, idx)
		diskNames = append(diskNames, d.Volume)
	}
	sort.Strings(diskNames)

	report := &ReconcileReport{
		SectorSize: sectorSizeOf(cards),
		Cards:      cardIDs,
		Disks:      diskNames,
		Summary:    map[string]int{},
	}

	seen := make(map[string]bool) // 已对账的 disk|card|rel，用于识别 extra
	for _, cardID := range cardIDs {
		card := cardMap[cardID]
		for _, cr := range card.Records {
			sourceInvalid := cr.MediaKind != "" && !cr.MediaValid
			for _, idx := range indexes {
				if !idx.cardSet[cardID] {
					continue // 该盘不含此卡目录，不产生缺失裁决
				}
				seen[idx.disk+"|"+recordKey(cr.CardID, cr.RelPath)] = true
				v := FileVerdict{
					CardID:       cr.CardID,
					Disk:         idx.disk,
					RelPath:      cr.RelPath,
					CardLength:   cr.ContentLength,
					CardSHA:      cr.SHA256,
					MediaChecked: cr.MediaKind != "",
				}
				dr, ok := idx.byKey[recordKey(cr.CardID, cr.RelPath)]
				if !ok {
					v.Status = StatusMissing
					v.Detail = "目标盘缺少该文件"
				} else {
					v.DiskLength = dr.ContentLength
					v.DiskSHA = dr.SHA256
					v = classify(v, cr, dr)
				}
				if sourceInvalid && v.Status == StatusOK {
					v.Status = StatusSourceMediaInvalid
					v.Detail = "源卡媒体结构异常: " + cr.MediaError
				}
				if !v.MediaChecked && v.Status == StatusOK {
					v.Status = StatusMediaUnchecked
				}
				if needsQuarantine(v.Status, opts) && !opts.DryRun {
					qp, qErr := quarantineFile(opts.QuarantineDir, idx, dr)
					if qErr != nil {
						return nil, qErr
					}
					v.Quarantined = true
					v.QuarantinePath = qp
				}
				report.Summary[v.Status]++
				report.Verdicts = append(report.Verdicts, v)
			}
		}
	}

	// 识别目标盘上的多余文件。
	for _, idx := range indexes {
		for _, dr := range idx.byKey {
			key := idx.disk + "|" + recordKey(dr.CardID, dr.RelPath)
			if seen[key] {
				continue
			}
			v := FileVerdict{
				CardID:       dr.CardID,
				Disk:         idx.disk,
				RelPath:      dr.RelPath,
				Status:       StatusExtra,
				DiskLength:   dr.ContentLength,
				DiskSHA:      dr.SHA256,
				MediaChecked: dr.MediaKind != "",
				Detail:       "目标盘文件在源卡清单中不存在",
			}
			if opts.QuarantineExtra && opts.QuarantineDir != "" && !opts.DryRun {
				qp, qErr := quarantineFile(opts.QuarantineDir, idx, dr)
				if qErr != nil {
					return nil, qErr
				}
				v.Quarantined = true
				v.QuarantinePath = qp
			}
			report.Summary[v.Status]++
			report.Verdicts = append(report.Verdicts, v)
		}
	}
	sort.Slice(report.Verdicts, func(a, b int) bool {
		va, vb := report.Verdicts[a], report.Verdicts[b]
		if va.CardID != vb.CardID {
			return va.CardID < vb.CardID
		}
		if va.Disk != vb.Disk {
			return va.Disk < vb.Disk
		}
		return va.RelPath < vb.RelPath
	})
	return report, nil
}

func classify(v FileVerdict, card, disk FileRecord) FileVerdict {
	if card.SHA256 == disk.SHA256 {
		v.Status = StatusOK
		return v
	}
	switch {
	case disk.ContentLength < card.ContentLength || disk.MediaError == ErrMediaTruncated.Error():
		v.Status = StatusTruncated
		v.Detail = fmt.Sprintf("副本在 %d 字节处被截断，源卡应为 %d 字节", disk.ContentLength, card.ContentLength)
	case disk.MediaKind != "" && !disk.MediaValid:
		v.Status = StatusCorrupt
		v.Detail = "媒体结构损坏: " + disk.MediaError
	default:
		v.Status = StatusCorrupt
		v.Detail = "SHA-256 不一致且长度相同，内容被改写"
	}
	return v
}

func needsQuarantine(status string, opts ReconcileOptions) bool {
	if opts.QuarantineDir == "" {
		return false
	}
	return status == StatusTruncated || status == StatusCorrupt
}

func sectorSizeOf(ms []*Manifest) int {
	for _, m := range ms {
		if len(m.Records) > 0 {
			return m.Records[0].SectorSize
		}
	}
	return DefaultSectorSize
}

// quarantineFile 将坏副本移动到隔离区，保留 disk/card/相对路径层级。
func quarantineFile(dir string, idx diskIndex, r FileRecord) (string, error) {
	src := filepath.Join(idx.root, filepath.FromSlash(r.RelPath))
	dst := filepath.Join(dir, idx.disk, r.CardID, filepath.FromSlash(r.RelPath))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	dst = uniquePath(dst)
	if err := moveFile(src, dst); err != nil {
		return "", fmt.Errorf("隔离 %q: %w", src, err)
	}
	return dst, nil
}

func uniquePath(p string) string {
	if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
		return p
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s.%d", p, i)
		if _, err := os.Stat(cand); errors.Is(err, os.ErrNotExist) {
			return cand
		}
	}
}

// moveFile 优先 rename，跨文件系统时回退为拷贝后删除。
func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	buf := make([]byte, DefaultSectorSize)
	if _, err := copyBuffer(out, in, buf); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Remove(src)
}

func copyBuffer(dst *os.File, src *os.File, buf []byte) (int64, error) {
	var written int64
	for {
		nr, er := src.Read(buf)
		if nr > 0 {
			nw, ew := dst.Write(buf[:nr])
			if nw < 0 || nr < nw {
				return written, errors.New("invalid write result")
			}
			written += int64(nw)
			if ew != nil {
				return written, ew
			}
			if nr != nw {
				return written, errors.New("short write")
			}
		}
		if er != nil {
			if errors.Is(er, os.ErrClosed) {
				return written, er
			}
			return written, nil
		}
	}
}

// WriteReport 落盘对账报告。
func WriteReport(path string, r *ReconcileReport) error {
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
