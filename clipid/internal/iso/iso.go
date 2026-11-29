// Package iso reads just enough of the ISO Base Media File Format
// (MP4/MOV/MXF-like MP4 containers) to recover camera metadata without
// pulling in third-party demuxers.
package iso

import (
	"bufio"
	"encoding/binary"
	"errors"
	"io"
	"regexp"
	"time"
)

// Box is one ISO BMFF atom header. Offsets are absolute in the file.
type Box struct {
	Type       string
	Offset     int64 // header offset
	DataOffset int64 // payload offset (after header)
	Size       int64 // total box size including header
	HeaderSize int64
	FullBox    bool // payload starts with version+flags
}

var containers = map[string]bool{
	"moov": true, "trak": true, "mdia": true, "minf": true,
	"stbl": true, "udta": true, "meta": true, "edts": true,
	"dinf": true, "mvex": true, "moof": true, "traf": true,
	"mfra": true, "skip": true,
}

var fullBoxes = map[string]bool{"meta": true}

type limitedReadSeeker struct {
	rs  io.ReadSeeker
	end int64
}

func (l *limitedReadSeeker) Seek(off int64, whence int) (int64, error) {
	var base int64
	switch whence {
	case io.SeekStart:
		base = 0
	case io.SeekCurrent:
		cur, err := l.rs.Seek(0, io.SeekCurrent)
		if err != nil {
			return 0, err
		}
		base = cur
	case io.SeekEnd:
		base = l.end
	}
	abs := base + off
	if abs < 0 || abs > l.end {
		return 0, errors.New("iso: seek outside box")
	}
	return l.rs.Seek(abs, io.SeekStart)
}

func (l *limitedReadSeeker) Read(p []byte) (int, error) {
	cur, err := l.rs.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	if cur >= l.end {
		return 0, io.EOF
	}
	if int64(len(p)) > l.end-cur {
		p = p[:l.end-cur]
	}
	return l.rs.Read(p)
}

// Walk invokes fn for every box inside [start, start+length). Container
// boxes are descended into automatically.
func Walk(rs io.ReadSeeker, start, length int64, fn func(Box) error) error {
	if _, err := rs.Seek(start, io.SeekStart); err != nil {
		return err
	}
	br := bufio.NewReader(&limitedReadSeeker{rs: rs, end: start + length})
	pos := start
	end := start + length
	for pos < end {
		var hdr [8]byte
		_, err := io.ReadFull(br, hdr[:])
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			return nil
		}
		if err != nil {
			return err
		}
		size := int64(binary.BigEndian.Uint32(hdr[0:4]))
		typ := string(hdr[4:8])
		headerSize := int64(8)
		if size == 1 {
			var ext [8]byte
			if _, err := io.ReadFull(br, ext[:]); err != nil {
				return err
			}
			size = int64(binary.BigEndian.Uint64(ext[:]))
			headerSize = 16
		} else if size == 0 {
			size = end - pos
		}
		if size < headerSize || pos+size > end {
			return nil // truncated tail; stop cleanly
		}
		b := Box{
			Type:       typ,
			Offset:     pos,
			DataOffset: pos + headerSize,
			Size:       size,
			HeaderSize: headerSize,
			FullBox:    fullBoxes[typ],
		}
		if err := fn(b); err != nil {
			return err
		}
		if containers[typ] {
			childStart := b.DataOffset
			if b.FullBox {
				childStart += 4
			}
			if err := Walk(rs, childStart, size-headerSize-(childStart-b.DataOffset), fn); err != nil {
				return err
			}
		}
		if _, err := rs.Seek(pos+size, io.SeekStart); err != nil {
			return err
		}
		br.Reset(&limitedReadSeeker{rs: rs, end: end})
		pos += size
	}
	return nil
}

// MovInfo holds the metadata recovered from moov/mvhd.
type MovInfo struct {
	Creation     time.Time
	Modification time.Time
	Timescale    uint32
	DurationSec  float64
}

const macEpochOffset = 2082844800 // seconds between 1904-01-01 and 1970-01-01

func macTime(sec uint64) time.Time {
	if sec <= macEpochOffset {
		return time.Time{}
	}
	return time.Unix(int64(sec-macEpochOffset), 0).UTC()
}

// ReadMovInfo parses the mvhd box payload.
func ReadMovInfo(rs io.ReadSeeker, b Box) (MovInfo, error) {
	payload := make([]byte, b.Size-b.HeaderSize)
	if _, err := rs.Seek(b.DataOffset, io.SeekStart); err != nil {
		return MovInfo{}, err
	}
	if _, err := io.ReadFull(rs, payload); err != nil {
		return MovInfo{}, err
	}
	if len(payload) < 5 {
		return MovInfo{}, errors.New("iso: mvhd too small")
	}
	var info MovInfo
	version := payload[0]
	if version == 1 {
		if len(payload) < 36 {
			return MovInfo{}, errors.New("iso: v1 mvhd too small")
		}
		created := binary.BigEndian.Uint64(payload[4:12])
		modified := binary.BigEndian.Uint64(payload[12:20])
		info.Creation = macTime(created)
		info.Modification = macTime(modified)
		info.Timescale = binary.BigEndian.Uint32(payload[20:24])
		dur := binary.BigEndian.Uint64(payload[24:32])
		if info.Timescale > 0 {
			info.DurationSec = float64(dur) / float64(info.Timescale)
		}
	} else {
		if len(payload) < 24 {
			return MovInfo{}, errors.New("iso: v0 mvhd too small")
		}
		created := binary.BigEndian.Uint32(payload[4:8])
		modified := binary.BigEndian.Uint32(payload[8:12])
		info.Creation = macTime(uint64(created))
		info.Modification = macTime(uint64(modified))
		info.Timescale = binary.BigEndian.Uint32(payload[12:16])
		dur := binary.BigEndian.Uint32(payload[16:20])
		if info.Timescale > 0 {
			info.DurationSec = float64(dur) / float64(info.Timescale)
		}
	}
	return info, nil
}

var (
	// HH:MM:SS:FF / HH;MM;SS;FF (drop-frame) / millisecond form.
	timecodeRE = regexp.MustCompile(`\b\d{2}[:;]\d{2}[:;]\d{2}[:;.]\d{2,3}\b`)
	serialRE   = regexp.MustCompile(`(?i)(?:serial[ _-]?(?:no|number|num)?|camera[ _-]?id|cam[ _-]?id|device[ _-]?id|s/n)["':=\s]{1,8}([A-Za-z0-9][A-Za-z0-9._-]{3,})`)
)

// ReadUDTAText concatenates the raw payload of every udta box so callers can
// regex-scan vendor metadata without knowing each manufacturer's layout.
func ReadUDTAText(rs io.ReadSeeker, b Box) ([]byte, error) {
	if _, err := rs.Seek(b.DataOffset, io.SeekStart); err != nil {
		return nil, err
	}
	out := make([]byte, b.Size-b.HeaderSize)
	if _, err := io.ReadFull(rs, out); err != nil {
		return nil, err
	}
	return out, nil
}

// ScanTimecodes returns de-duplicated timecode-like strings found in raw bytes.
func ScanTimecodes(raw []byte) []string {
	matches := timecodeRE.FindAll(raw, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		s := string(m)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// ScanSerials returns de-duplicated serial-like strings found in raw bytes.
func ScanSerials(raw []byte) []string {
	seen := map[string]bool{}
	var out []string
	for _, m := range serialRE.FindAllSubmatch(raw, -1) {
		s := string(m[1])
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
