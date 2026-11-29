package reanchor

import (
	"encoding/hex"
	"strconv"
	"strings"
)

// ParseHash decodes a hex-encoded 64-bit perceptual fingerprint. Empty or
// malformed hashes decode to (0, false) so callers can treat them as absent.
func ParseHash(value string) (uint64, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, false
	}
	raw, err := hex.DecodeString(value)
	if err != nil || len(raw) != 8 {
		return 0, false
	}
	var h uint64
	for _, b := range raw {
		h = h<<8 | uint64(b)
	}
	return h, true
}

// EncodeHash renders a perceptual fingerprint as 16 hex characters.
func EncodeHash(h uint64) string {
	raw := make([]byte, 8)
	for i := 7; i >= 0; i-- {
		raw[i] = byte(h)
		h >>= 8
	}
	return hex.EncodeToString(raw)
}

// HammingDistance counts differing bits between two fingerprints.
func HammingDistance(a, b uint64) int {
	x := a ^ b
	count := 0
	for x != 0 {
		x &= x - 1
		count++
	}
	return count
}

// ContentMatch describes how two fingerprints compare.
type ContentMatch int

const (
	ContentAbsent ContentMatch = iota
	ContentExact
	ContentPerceptual
	ContentMismatch
)

// CompareHash classifies the relationship between an annotation frame hash and
// a clip content hash. threshold is the maximum Hamming distance considered
// perceptually equivalent.
func CompareHash(frameHash, clipHash string, threshold int) ContentMatch {
	fh, fok := ParseHash(frameHash)
	ch, cok := ParseHash(clipHash)
	if !fok || !cok {
		return ContentAbsent
	}
	if fh == ch {
		return ContentExact
	}
	if HammingDistance(fh, ch) <= threshold {
		return ContentPerceptual
	}
	return ContentMismatch
}

// MustParseHash is a test/helper convenience that panics on bad input.
func MustParseHash(value string) uint64 {
	h, ok := ParseHash(value)
	if !ok {
		panic("invalid perceptual hash: " + strconv.Quote(value))
	}
	return h
}
