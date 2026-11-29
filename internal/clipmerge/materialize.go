package clipmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Materialize concatenates the planned byte ranges into dest. Sources must
// already have passed VerifySources.
func Materialize(report *Report, root, dest string, force bool) (string, error) {
	if report == nil {
		return "", fmt.Errorf("report is nil")
	}
	destAbs, err := filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	for _, r := range report.Asset.Ranges {
		srcAbs, err := filepath.Abs(resolvePath(root, r.Source))
		if err != nil {
			return "", err
		}
		if srcAbs == destAbs {
			return "", fmt.Errorf("refusing to overwrite source clip %s", srcAbs)
		}
	}
	if !force {
		if _, err := os.Stat(dest); err == nil {
			return "", fmt.Errorf("%s already exists (use -force to replace it)", dest)
		} else if !os.IsNotExist(err) {
			return "", err
		}
	}
	if err := os.MkdirAll(filepath.Dir(destAbs), 0o755); err != nil {
		return "", fmt.Errorf("create output directory: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(destAbs), ".clipstitch-*")
	if err != nil {
		return "", fmt.Errorf("create temporary output: %w", err)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(tmpName)
		}
	}()
	h := sha256.New()
	writer := io.MultiWriter(tmp, h)
	for _, r := range report.Asset.Ranges {
		if err := appendRange(writer, resolvePath(root, r.Source), r); err != nil {
			return "", err
		}
	}
	if err := tmp.Sync(); err != nil {
		return "", fmt.Errorf("sync output: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("close output: %w", err)
	}
	if err := os.Rename(tmpName, destAbs); err != nil {
		return "", fmt.Errorf("install output: %w", err)
	}
	ok = true
	return hex.EncodeToString(h.Sum(nil)), nil
}

func appendRange(dst io.Writer, path string, r ByteRange) error {
	f, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open source %s: %w", path, err)
	}
	defer f.Close()
	section := io.NewSectionReader(f, r.Offset, r.Bytes)
	n, err := io.CopyN(dst, section, r.Bytes)
	if err != nil {
		return fmt.Errorf("copy %s[%d:%d]: %w", path, r.Offset, r.Offset+r.Bytes, err)
	}
	if n != r.Bytes {
		return fmt.Errorf("copy %s[%d:%d]: copied %d bytes", path, r.Offset, r.Offset+r.Bytes, n)
	}
	return nil
}
