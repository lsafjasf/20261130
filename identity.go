package conform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"
)

// Identity is the four-layer identity for a conformed render.
//
// The frame interval is inclusive. SourceSHA256 is always a lowercase
// hexadecimal SHA-256 digest and Version is normalized by NormalizeVersion.
type Identity struct {
	ShotName     string `json:"shot_name"`
	SourceSHA256 string `json:"source_sha256"`
	StartFrame   int64  `json:"start_frame"`
	EndFrame     int64  `json:"end_frame"`
	Version      string `json:"version"`
}

var versionPattern = regexp.MustCompile(`(?i)^(?:v(?:er(?:sion)?)?[._-]?)?([0-9]+)([a-z]?)$`)

// NormalizeVersion converts common version spellings to one canonical tag.
// Numeric tags are padded to at least three digits: v1, V001 and 1 all become
// v001. Letter suffixes are preserved, for example v12b becomes v012b.
func NormalizeVersion(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return "", errors.New("version is empty")
	}

	match := versionPattern.FindStringSubmatch(value)
	if match == nil {
		return value, nil
	}
	number := strings.TrimLeft(match[1], "0")
	if number == "" {
		number = "0"
	}
	if len(number) < 3 {
		number = strings.Repeat("0", 3-len(number)) + number
	}
	return "v" + number + match[2], nil
}

// NormalizeSHA256 accepts a plain digest or a sha256:-prefixed digest.
func NormalizeSHA256(value string) (string, error) {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.TrimPrefix(value, "sha256:")
	if len(value) != sha256.Size*2 {
		return "", fmt.Errorf("SHA-256 must contain 64 hexadecimal characters")
	}
	if _, err := hex.DecodeString(value); err != nil {
		return "", fmt.Errorf("invalid SHA-256: %w", err)
	}
	return value, nil
}

// NewIdentity validates and canonicalizes all four identity layers.
func NewIdentity(shotName, sourceSHA256 string, startFrame, endFrame int64, version string) (Identity, error) {
	shotName = strings.TrimSpace(shotName)
	if shotName == "" {
		return Identity{}, errors.New("shot name is empty")
	}
	if endFrame < startFrame {
		return Identity{}, fmt.Errorf("end frame %d is before start frame %d", endFrame, startFrame)
	}
	sourceSHA256, err := NormalizeSHA256(sourceSHA256)
	if err != nil {
		return Identity{}, err
	}
	version, err = NormalizeVersion(version)
	if err != nil {
		return Identity{}, err
	}
	return Identity{
		ShotName:     shotName,
		SourceSHA256: sourceSHA256,
		StartFrame:   startFrame,
		EndFrame:     endFrame,
		Version:      version,
	}, nil
}

// Key returns an unambiguous canonical representation used for grouping.
func (identity Identity) Key() string {
	// A JSON tuple avoids delimiter collisions in shot names and versions.
	encoded, _ := json.Marshal([]any{
		identity.ShotName,
		identity.SourceSHA256,
		identity.StartFrame,
		identity.EndFrame,
		identity.Version,
	})
	return string(encoded)
}

// ID returns a short stable identifier derived from the canonical key.
func (identity Identity) ID() string {
	sum := sha256.Sum256([]byte(identity.Key()))
	return hex.EncodeToString(sum[:8])
}

// HashFile streams a regular file through SHA-256.
func HashFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}

	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	if info, err := file.Stat(); err != nil {
		return "", err
	} else if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	return HashReader(file)
}

// HashReader hashes all bytes read from reader.
func HashReader(reader io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, reader); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
