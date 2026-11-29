// Package wavio decodes RIFF/WAVE audio using only the Go standard library.
package wavio

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
)

const (
	formatPCM        = 1
	formatFloat      = 3
	formatExtensible = 0xfffe
)

type Audio struct {
	SampleRate int
	Channels   int
	Bits       int
	Frames     int
	Samples    []float64
}

func ReadFile(path string) (*Audio, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read wav: %w", err)
	}
	audio, err := Decode(data)
	if err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	return audio, nil
}

// Decode accepts little-endian PCM or IEEE-float WAVE files. Multi-channel
// input is mixed down to mono; the original channel count remains available
// for reporting.
func Decode(data []byte) (*Audio, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		return nil, errors.New("not a RIFF/WAVE file")
	}

	var (
		formatTag  uint16
		channels   int
		sampleRate int
		bits       int
		blockAlign int
		pcmData    []byte
		haveFormat bool
	)

	for off := 12; off+8 <= len(data); {
		id := string(data[off : off+4])
		size := int(binary.LittleEndian.Uint32(data[off+4 : off+8]))
		off += 8
		if size < 0 || off+size > len(data) {
			size = len(data) - off
		}
		chunk := data[off : off+size]

		switch id {
		case "fmt ":
			if len(chunk) < 16 {
				return nil, errors.New("short fmt chunk")
			}
			formatTag = binary.LittleEndian.Uint16(chunk[0:2])
			channels = int(binary.LittleEndian.Uint16(chunk[2:4]))
			sampleRate = int(binary.LittleEndian.Uint32(chunk[4:8]))
			blockAlign = int(binary.LittleEndian.Uint16(chunk[12:14]))
			bits = int(binary.LittleEndian.Uint16(chunk[14:16]))
			if formatTag == formatExtensible {
				if len(chunk) < 26 {
					return nil, errors.New("short WAVE_FORMAT_EXTENSIBLE chunk")
				}
				formatTag = binary.LittleEndian.Uint16(chunk[24:26])
			}
			haveFormat = true
		case "data":
			if pcmData == nil {
				pcmData = chunk
			}
		}

		off += size
		if size&1 != 0 {
			off++
		}
	}

	if !haveFormat {
		return nil, errors.New("missing fmt chunk")
	}
	if pcmData == nil {
		return nil, errors.New("missing data chunk")
	}
	if channels < 1 || channels > 32 {
		return nil, fmt.Errorf("unsupported channel count %d", channels)
	}
	if sampleRate < 1000 || sampleRate > 768000 {
		return nil, fmt.Errorf("unsupported sample rate %d", sampleRate)
	}
	if blockAlign <= 0 {
		return nil, errors.New("invalid block alignment")
	}

	bytesPerSample, err := sampleWidth(formatTag, bits)
	if err != nil {
		return nil, err
	}
	if blockAlign < channels*bytesPerSample {
		return nil, fmt.Errorf("block alignment %d is smaller than one frame", blockAlign)
	}

	frames := len(pcmData) / blockAlign
	if frames == 0 {
		return nil, errors.New("empty audio data")
	}
	samples := make([]float64, frames)
	for frame := 0; frame < frames; frame++ {
		base := frame * blockAlign
		var sum float64
		for ch := 0; ch < channels; ch++ {
			start := base + ch*bytesPerSample
			value, err := decodeSample(pcmData[start:start+bytesPerSample], formatTag, bits)
			if err != nil {
				return nil, err
			}
			sum += value
		}
		samples[frame] = sum / float64(channels)
	}

	return &Audio{
		SampleRate: sampleRate,
		Channels:   channels,
		Bits:       bits,
		Frames:     frames,
		Samples:    samples,
	}, nil
}

func sampleWidth(format uint16, bits int) (int, error) {
	switch format {
	case formatPCM:
		if bits != 8 && bits != 16 && bits != 24 && bits != 32 {
			return 0, fmt.Errorf("unsupported PCM bit depth %d", bits)
		}
		return bits / 8, nil
	case formatFloat:
		if bits != 32 && bits != 64 {
			return 0, fmt.Errorf("unsupported float bit depth %d", bits)
		}
		return bits / 8, nil
	default:
		return 0, fmt.Errorf("unsupported WAVE format 0x%04x", format)
	}
}

func decodeSample(raw []byte, format uint16, bits int) (float64, error) {
	if format == formatFloat {
		if bits == 32 {
			return float64(math.Float32frombits(binary.LittleEndian.Uint32(raw))), nil
		}
		return math.Float64frombits(binary.LittleEndian.Uint64(raw)), nil
	}

	switch bits {
	case 8:
		return (float64(raw[0]) - 128) / 128, nil
	case 16:
		return float64(int16(binary.LittleEndian.Uint16(raw))) / 32768, nil
	case 24:
		v := int32(raw[0]) | int32(raw[1])<<8 | int32(raw[2])<<16
		if v&0x800000 != 0 {
			v |= ^int32(0xffffff)
		}
		return float64(v) / 8388608, nil
	case 32:
		return float64(int32(binary.LittleEndian.Uint32(raw))) / 2147483648, nil
	default:
		return 0, fmt.Errorf("unsupported sample width %d", bits)
	}
}
