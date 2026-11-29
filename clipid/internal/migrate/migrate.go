// Package migrate executes migration plans without ever overwriting data.
package migrate

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"clipid/internal/media"
)

// JournalEntry records one executed or skipped file operation.
type JournalEntry struct {
	TimeUTC string `json:"timeUtc"`
	Action  string `json:"action"`
	From    string `json:"from"`
	To      string `json:"to,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Bytes   int64  `json:"bytes,omitempty"`
}

// Result summarizes a run.
type Result struct {
	Copied  int
	Skipped int
	Blocked int
	Entries []JournalEntry
}

// Apply copies every unique clip into its deterministic target slot.
// Existing targets never get overwritten; duplicates are skipped.
func Apply(records []*media.Record, journalPath string) (Result, error) {
	var res Result
	jf, err := os.OpenFile(journalPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return res, err
	}
	defer jf.Close()

	writtenHashes := map[string]bool{}
	for _, r := range records {
		if media.HasBlockingConflict(r) {
			res.Blocked++
			res.Entries = append(res.Entries, JournalEntry{
				TimeUTC: nowUTC(), Action: "blocked", From: r.SourcePath,
				Reason: "unresolved target-name collision",
			})
			continue
		}
		if writtenHashes[r.SHA256] || isDuplicate(r) {
			res.Skipped++
			res.Entries = append(res.Entries, JournalEntry{
				TimeUTC: nowUTC(), Action: "skip-duplicate", From: r.SourcePath,
				To: r.TargetPath, Reason: "identical SHA-256 already migrated",
			})
			continue
		}
		if err := os.MkdirAll(filepath.Dir(r.TargetPath), 0o755); err != nil {
			return res, err
		}
		if _, statErr := os.Stat(r.TargetPath); statErr == nil {
			res.Blocked++
			res.Entries = append(res.Entries, JournalEntry{
				TimeUTC: nowUTC(), Action: "blocked", From: r.SourcePath,
				To: r.TargetPath, Reason: "target already exists; refusing to overwrite",
			})
			continue
		}
		n, err := copyNoClobber(r.SourcePath, r.TargetPath)
		if err != nil {
			return res, err
		}
		if err := verifySize(r.TargetPath, r.Size); err != nil {
			return res, err
		}
		writtenHashes[r.SHA256] = true
		res.Copied++
		res.Entries = append(res.Entries, JournalEntry{
			TimeUTC: nowUTC(), Action: "copy", From: r.SourcePath,
			To: r.TargetPath, Bytes: n,
		})
	}

	for _, e := range res.Entries {
		line, _ := json.Marshal(e)
		if _, err := jf.Write(append(line, '\n')); err != nil {
			return res, err
		}
	}
	return res, nil
}

func isDuplicate(r *media.Record) bool {
	for _, c := range r.Conflicts {
		if c.Kind == media.KindExactDuplicate {
			return true
		}
	}
	return false
}

func copyNoClobber(src, dst string) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()

	tmp := dst + ".part-" + fmt.Sprintf("%d", time.Now().UnixNano())
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	n, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		os.Remove(tmp)
		return 0, copyErr
	}
	if closeErr != nil {
		os.Remove(tmp)
		return 0, closeErr
	}
	if err := os.Link(tmp, dst); err != nil {
		if errors.Is(err, os.ErrExist) {
			os.Remove(tmp)
			return 0, fmt.Errorf("target appeared during migration: %s", dst)
		}
		os.Remove(tmp)
		return 0, err
	}
	os.Remove(tmp)
	return n, nil
}

func verifySize(path string, want int64) error {
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	if fi.Size() != want {
		return fmt.Errorf("size mismatch for %s: got %d want %d", path, fi.Size(), want)
	}
	return nil
}

func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }
