package clipmerge

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// VerifySources checks file sizes and every declared head/tail SHA-256 probe.
// Relative clip paths are resolved below root.
func VerifySources(m *Manifest, root string) error {
	if m == nil {
		return fmt.Errorf("manifest is nil")
	}
	for i := range m.Clips {
		c := &m.Clips[i]
		name := strings.TrimSpace(c.ID)
		path := resolvePath(root, c.Path)
		f, err := os.Open(path)
		if err != nil {
			return fmt.Errorf("clip %q: open %s: %w", name, path, err)
		}
		info, err := f.Stat()
		if err == nil && info.Size() != c.Size {
			err = fmt.Errorf("size is %d, manifest says %d", info.Size(), c.Size)
		}
		if err == nil && c.Head != nil {
			err = verifyProbe(f, path, name, "head", *c.Head)
		}
		if err == nil && c.Tail != nil {
			err = verifyProbe(f, path, name, "tail", *c.Tail)
		}
		closeErr := f.Close()
		if err != nil {
			return fmt.Errorf("clip %q: %w", name, err)
		}
		if closeErr != nil {
			return fmt.Errorf("clip %q: close %s: %w", name, path, closeErr)
		}
	}
	return nil
}

func verifyProbe(f *os.File, path, clipName, side string, p Probe) error {
	if p.Offset < 0 || p.Bytes <= 0 {
		return fmt.Errorf("%s probe has invalid byte range", side)
	}
	want := strings.ToLower(strings.TrimSpace(p.SHA256))
	want = strings.TrimPrefix(want, "sha256:")
	want = strings.TrimSpace(want)
	h := sha256.New()
	section := io.NewSectionReader(f, p.Offset, p.Bytes)
	n, err := io.Copy(h, section)
	if err != nil {
		return fmt.Errorf("%s probe read: %w", side, err)
	}
	if n != p.Bytes {
		return fmt.Errorf("%s probe read %d of %d bytes", side, n, p.Bytes)
	}
	got := hex.EncodeToString(h.Sum(nil))
	if got != want {
		return fmt.Errorf("%s SHA-256 mismatch in %s: got %s, want %s", side, path, got, want)
	}
	return nil
}

func resolvePath(root, path string) string {
	if filepath.IsAbs(path) || root == "" {
		return path
	}
	return filepath.Join(root, path)
}
