package wavio

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestDecodePCM16StereoDownmix(t *testing.T) {
	data := make([]byte, 0, 8)
	data = append(data, pcm16(16384)...)  // +0.5
	data = append(data, pcm16(-8192)...)  // -0.25
	data = append(data, pcm16(-32768)...) // -1.0
	data = append(data, pcm16(32767)...)  // about +1.0
	audio, err := Decode(wavFile(formatPCM, 2, 16, 48000, data))
	if err != nil {
		t.Fatal(err)
	}
	if audio.Channels != 2 || audio.SampleRate != 48000 || audio.Frames != 2 {
		t.Fatalf("unexpected audio metadata: %+v", audio)
	}
	if math.Abs(audio.Samples[0]-0.125) > 1e-6 {
		t.Fatalf("stereo downmix = %g, want 0.125", audio.Samples[0])
	}
	if math.Abs(audio.Samples[1]) > 1e-4 {
		t.Fatalf("second stereo downmix = %g, want about 0", audio.Samples[1])
	}
}

func TestDecodePCM24AndFloat32(t *testing.T) {
	pcm := []byte{0x00, 0x00, 0x40, 0x00, 0x00, 0x80}
	audio, err := Decode(wavFile(formatPCM, 1, 24, 16000, pcm))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(audio.Samples[0]-0.5) > 1e-6 || math.Abs(audio.Samples[1]+1) > 1e-6 {
		t.Fatalf("24-bit decode = %v", audio.Samples)
	}

	floatData := make([]byte, 8)
	binary.LittleEndian.PutUint32(floatData[0:4], math.Float32bits(-0.25))
	binary.LittleEndian.PutUint32(floatData[4:8], math.Float32bits(0.75))
	audio, err = Decode(wavFile(formatFloat, 1, 32, 44100, floatData))
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(audio.Samples[0]+0.25) > 1e-7 || math.Abs(audio.Samples[1]-0.75) > 1e-7 {
		t.Fatalf("float decode = %v", audio.Samples)
	}
}

func TestDecodeRejectsMalformed(t *testing.T) {
	if _, err := Decode([]byte("not a wave")); err == nil {
		t.Fatal("expected malformed input error")
	}
	bad := wavFile(formatPCM, 1, 12, 48000, []byte{0, 0})
	if _, err := Decode(bad); err == nil {
		t.Fatal("expected unsupported bit depth error")
	}
}

func pcm16(value int16) []byte {
	out := make([]byte, 2)
	binary.LittleEndian.PutUint16(out, uint16(value))
	return out
}

func wavFile(format uint16, channels, bits, sampleRate int, data []byte) []byte {
	blockAlign := channels * bits / 8
	byteRate := sampleRate * blockAlign
	fmtChunk := make([]byte, 16)
	binary.LittleEndian.PutUint16(fmtChunk[0:2], format)
	binary.LittleEndian.PutUint16(fmtChunk[2:4], uint16(channels))
	binary.LittleEndian.PutUint32(fmtChunk[4:8], uint32(sampleRate))
	binary.LittleEndian.PutUint32(fmtChunk[8:12], uint32(byteRate))
	binary.LittleEndian.PutUint16(fmtChunk[12:14], uint16(blockAlign))
	binary.LittleEndian.PutUint16(fmtChunk[14:16], uint16(bits))

	padding := len(data) & 1
	total := 4 + 8 + len(fmtChunk) + 8 + len(data) + padding
	out := make([]byte, 0, 8+total)
	out = append(out, "RIFF"...)
	out = appendUint32(out, uint32(total))
	out = append(out, "WAVE"...)
	out = append(out, "fmt "...)
	out = appendUint32(out, uint32(len(fmtChunk)))
	out = append(out, fmtChunk...)
	out = append(out, "data"...)
	out = appendUint32(out, uint32(len(data)))
	out = append(out, data...)
	if padding != 0 {
		out = append(out, 0)
	}
	return out
}

func appendUint32(dst []byte, value uint32) []byte {
	var raw [4]byte
	binary.LittleEndian.PutUint32(raw[:], value)
	return append(dst, raw[:]...)
}
