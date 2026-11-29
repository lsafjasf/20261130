package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
)

// MediaKind 是基于内容签名识别出的媒体容器类型。
type MediaKind string

const (
	MediaJPEG MediaKind = "jpeg"
	MediaPNG  MediaKind = "png"
	MediaTIFF MediaKind = "tiff" // 含 DNG/CR2/NEF/ARW 等 TIFF 系相机原始格式
	MediaBMFF MediaKind = "bmff" // MP4/MOV/CR3/HEIF 等 ISO 基媒体文件
	MediaNone MediaKind = ""     // 非已知媒体：仅靠哈希裁决
)

// 已知文件容器尾部缺失时返回 ErrMediaTruncated，
// 结构可解析但内部不一致时返回 ErrMediaCorrupt。
var (
	ErrMediaTruncated = errors.New("media container truncated")
	ErrMediaCorrupt   = errors.New("media container corrupt")
)

var (
	pngSig  = []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}
	ftypSig = []byte("ftyp")
)

// SniffMedia 只依据字节签名识别类型，不看扩展名与时间。
func SniffMedia(head []byte) MediaKind {
	switch {
	case len(head) >= 2 && head[0] == 0xff && head[1] == 0xd8:
		return MediaJPEG
	case bytes.HasPrefix(head, pngSig):
		return MediaPNG
	case len(head) >= 4 && (bytes.Equal(head[:4], []byte{'I', 'I', 0x2a, 0}) ||
		bytes.Equal(head[:4], []byte{'M', 'M', 0, 0x2a}) ||
		bytes.Equal(head[:4], []byte{'I', 'I', 0x2b, 0}) ||
		bytes.Equal(head[:4], []byte{'M', 'M', 0, 0x2b})):
		return MediaTIFF
	case len(head) >= 12 && bytes.Equal(head[4:8], ftypSig):
		return MediaBMFF
	default:
		return MediaNone
	}
}

// ValidateMedia 校验已知容器的结构边界是否完整。
// 未知类型返回 nil，由调用方降级为仅哈希校验。
func ValidateMedia(path string, kind MediaKind) error {
	if kind == MediaNone {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	switch kind {
	case MediaJPEG:
		return validateJPEG(f)
	case MediaPNG:
		return validatePNG(f)
	case MediaTIFF:
		return validateTIFF(f)
	case MediaBMFF:
		return validateBMFF(f)
	default:
		return nil
	}
}

// validateJPEG 读取全部字节并要求以 EOI(0xffd9) 结束。
func validateJPEG(r io.ReadSeeker) error {
	head := make([]byte, 2)
	if _, err := io.ReadFull(r, head); err != nil {
		return ErrMediaTruncated
	}
	if head[0] != 0xff || head[1] != 0xd8 {
		return ErrMediaCorrupt
	}
	data, err := io.ReadAll(r)
	if err != nil {
		return err
	}
	if len(data) < 2 || data[len(data)-2] != 0xff || data[len(data)-1] != 0xd9 {
		return ErrMediaTruncated
	}
	return nil
}

// validatePNG 沿 chunk 链走到 IEND。
func validatePNG(r io.ReadSeeker) error {
	sig := make([]byte, 8)
	if _, err := io.ReadFull(r, sig); err != nil {
		return ErrMediaTruncated
	}
	if !bytes.Equal(sig, pngSig) {
		return ErrMediaCorrupt
	}
	var lenBuf [4]byte
	var hdr [4]byte
	for {
		if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
			return ErrMediaTruncated
		}
		chunkLen := binary.BigEndian.Uint32(lenBuf[:])
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return ErrMediaTruncated
		}
		// 跳过 chunk 数据与 4 字节 CRC。
		if _, err := r.Seek(int64(chunkLen)+4, io.SeekCurrent); err != nil {
			return ErrMediaTruncated
		}
		if string(hdr[:]) == "IEND" {
			return nil
		}
	}
}

// validateTIFF 校验 TIFF/IFD0 偏移可达且 IFD 表落在文件边界内。
func validateTIFF(r io.ReadSeeker) error {
	var head [8]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return ErrMediaTruncated
	}
	var order binary.ByteOrder = binary.LittleEndian
	switch {
	case bytes.Equal(head[:2], []byte{'I', 'I'}):
		order = binary.LittleEndian
	case bytes.Equal(head[:2], []byte{'M', 'M'}):
		order = binary.BigEndian
	default:
		return ErrMediaCorrupt
	}
	ifdOff := order.Uint32(head[4:8])
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if int64(ifdOff)+2 > size {
		return ErrMediaTruncated
	}
	if _, err := r.Seek(int64(ifdOff), io.SeekStart); err != nil {
		return ErrMediaTruncated
	}
	var cntBuf [2]byte
	if _, err := io.ReadFull(r, cntBuf[:]); err != nil {
		return ErrMediaTruncated
	}
	entries := int(order.Uint16(cntBuf[:]))
	end := int64(ifdOff) + 2 + int64(entries)*12 + 4
	if end > size {
		return ErrMediaTruncated
	}
	return nil
}

// validateBMFF 沿顶层 box 链遍历，要求存在 moov 且所有 box 完整。
func validateBMFF(r io.ReadSeeker) error {
	size, err := r.Seek(0, io.SeekEnd)
	if err != nil {
		return err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var pos int64
	haveMOOV := false
	for pos < size {
		var hdr [8]byte
		if _, err := io.ReadFull(r, hdr[:]); err != nil {
			return ErrMediaTruncated
		}
		boxSize := int64(binary.BigEndian.Uint32(hdr[:4]))
		boxType := string(hdr[4:8])
		switch boxSize {
		case 0: // box 延伸到文件末尾
			boxSize = size - pos
		case 1: // 64 位 largesize
			var ext [8]byte
			if _, err := io.ReadFull(r, ext[:]); err != nil {
				return ErrMediaTruncated
			}
			boxSize = int64(binary.BigEndian.Uint64(ext[:]))
		}
		if boxSize < 8 || pos+boxSize > size {
			return ErrMediaTruncated
		}
		if boxType == "moov" {
			haveMOOV = true
		}
		pos += boxSize
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return ErrMediaTruncated
		}
	}
	if !haveMOOV {
		return ErrMediaCorrupt
	}
	return nil
}
