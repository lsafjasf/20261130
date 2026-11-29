package reanchor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteTextReport writes a human-readable review sheet. Resolved notes are
// listed compactly; ambiguous and unmatched ones get full candidate detail.
func WriteTextReport(path string, report ReanchorReport) error {
	var b strings.Builder

	fmt.Fprintf(&b, "Re-anchor report: %s -> %s (%d fps)\n",
		report.OldRevision, report.NewRevision, report.FPS)
	fmt.Fprintf(&b, "summary: %d resolved, %d need review, %d unmatched, %d total\n\n",
		report.Resolved, report.Ambiguous, report.Unmatched, len(report.Results))

	for _, r := range report.Results {
		fmt.Fprintf(&b, "[%s] %s %q\n", strings.ToUpper(r.Status), r.AnnotationID, r.Annotation.Text)
		if r.Placement != nil {
			fmt.Fprintf(&b, "  -> clip %s track %d at %s\n",
				r.Placement.ClipID, r.Placement.Track,
				FormatTimecode(r.Placement.Start, report.FPS))
		}
		for _, w := range r.Warnings {
			fmt.Fprintf(&b, "  ! %s\n", w)
		}
		for _, c := range r.Candidates {
			tag := ""
			if c.IsSplit {
				tag = " [split]"
			}
			fmt.Fprintf(&b, "  candidate clip %s track %d at %s score %.3f%s\n",
				c.ClipID, c.Track, FormatTimecode(c.Start, report.FPS), c.Score, tag)
			for _, s := range c.Signals {
				fmt.Fprintf(&b, "      - %s (w=%.2f): %s\n", s.Code, s.Weight, s.Message)
			}
			for _, cfl := range c.Conflicts {
				fmt.Fprintf(&b, "      x %s\n", cfl)
			}
			for _, reason := range c.Reasons {
				fmt.Fprintf(&b, "      ? %s\n", reason)
			}
		}
		b.WriteString("\n")
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create output directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return fmt.Errorf("write text report %s: %w", path, err)
	}
	return nil
}
