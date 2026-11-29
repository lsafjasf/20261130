package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
)

// DefaultSectorSize 是默认按物理扇区对齐的读取块大小（字节）。
const DefaultSectorSize = 512

// SectorResult 记录一次完整文件读取的扇区计量结果。
type SectorResult struct {
	SectorSize    int   `json:"sector_size"`     // 每次读取的对齐块大小
	ReadCount     int   `json:"read_count"`      // 实际发起的读取次数
	SectorReadLen int64 `json:"sector_read_len"` // 扇区读取长度：所有读取请求字节之和
	ContentLength int64 `json:"content_length"`  // 文件真实字节数（最后一块可能短读）
}

// sectorReader 包装底层 reader，统计每次读取请求的长度与次数。
type sectorReader struct {
	r         io.Reader
	sector    int
	reads     int
	sectorLen int64
}

func (s *sectorReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if n > 0 {
		s.reads++
		s.sectorLen += int64(len(p))
	}
	return n, err
}

// HashFile 以固定扇区块流式读取文件，返回 SHA-256 与扇区计量。
// 不缓存整个文件，适合大体积媒体。
func HashFile(path string, sectorSize int) (string, SectorResult, error) {
	if sectorSize <= 0 {
		sectorSize = DefaultSectorSize
	}
	f, err := os.Open(path)
	if err != nil {
		return "", SectorResult{}, err
	}
	defer f.Close()

	sr := &sectorReader{r: f, sector: sectorSize}
	buf := make([]byte, sectorSize)
	h := sha256.New()
	n, err := io.CopyBuffer(h, sr, buf)
	if err != nil && !errors.Is(err, io.EOF) {
		return "", SectorResult{}, err
	}
	res := SectorResult{
		SectorSize:    sectorSize,
		ReadCount:     sr.reads,
		SectorReadLen: sr.sectorLen,
		ContentLength: n,
	}
	return hex.EncodeToString(h.Sum(nil)), res, nil
}
