package media

import (
	"os"
	"strings"
	"time"

	"clipid/internal/iso"
)

// ContainerInfo holds identity-relevant metadata recovered from a clip.
type ContainerInfo struct {
	Brand       string
	Creation    time.Time
	Timescale   uint32
	DurationSec float64
	Serials     []Value
	Timecodes   []Value
	ParseError  string
}

// AnalyzeContainer reads MP4/MOV atoms. Unsupported or truncated files return
// a populated error field instead of failing the whole scan.
func AnalyzeContainer(path string) ContainerInfo {
	f, err := os.Open(path)
	if err != nil {
		return ContainerInfo{ParseError: err.Error()}
	}
	defer f.Close()

	fi, err := f.Stat()
	if err != nil {
		return ContainerInfo{ParseError: err.Error()}
	}

	var info ContainerInfo
	var udtaRaw []byte
	walkErr := iso.Walk(f, 0, fi.Size(), func(b iso.Box) error {
		switch b.Type {
		case "ftyp":
			if info.Brand == "" {
				buf := make([]byte, 4)
				if _, err := f.ReadAt(buf, b.DataOffset); err == nil {
					info.Brand = strings.TrimSpace(string(buf))
				}
			}
		case "mvhd":
			mov, err := iso.ReadMovInfo(f, b)
			if err != nil {
				info.ParseError = err.Error()
				return nil
			}
			if info.Creation.IsZero() {
				info.Creation = mov.Creation
			}
			info.Timescale = mov.Timescale
			info.DurationSec = mov.DurationSec
		case "udta":
			raw, err := iso.ReadUDTAText(f, b)
			if err == nil {
				udtaRaw = append(udtaRaw, raw...)
			}
		}
		return nil
	})
	if walkErr != nil && info.ParseError == "" {
		info.ParseError = walkErr.Error()
	}

	if len(udtaRaw) > 0 {
		for _, tc := range iso.ScanTimecodes(udtaRaw) {
			info.Timecodes = append(info.Timecodes, Value{Value: tc, Key: "udta"})
		}
		for _, sn := range iso.ScanSerials(udtaRaw) {
			info.Serials = append(info.Serials, Value{Value: sn, Key: "udta"})
		}
	}
	if info.Brand == "" && info.ParseError == "" {
		info.ParseError = "no ftyp box; not an ISO BMFF container"
	}
	return info
}
