package media

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
)

// HashFile streams a SHA-256 over path so large clips are never fully loaded.
func HashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ShortHash returns the first n hex chars of a full SHA-256 digest.
func ShortHash(full string, n int) string {
	if len(full) < n {
		return full
	}
	return full[:n]
}

// Lengthen returns a longer deterministic prefix when two distinct digests
// collide at the current short length; 32 chars is the whole digest.
func Lengthen(n int) int {
	switch {
	case n < 12:
		return 12
	case n < 16:
		return 16
	case n < 24:
		return 24
	default:
		return 32
	}
}
