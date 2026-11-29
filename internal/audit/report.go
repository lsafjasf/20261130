package audit

import (
	"fmt"
	"io"
)

// WriteText renders a human-readable version of the report.
func WriteText(w io.Writer, r Report) {
	fmt.Fprintf(w, "lens metadata audit: %d segment(s), %d finding(s)\n", len(r.Segments), len(r.Findings))
	fmt.Fprintf(w, "summary: carried_over=%d mismatched=%d needs_review=%d\n\n",
		r.Summary[CarriedOver], r.Summary[Mismatched], r.Summary[NeedsReview])
	for _, f := range r.Findings {
		end := ""
		if f.End > f.Start {
			end = fmt.Sprintf("..%.3f", f.End)
		}
		fmt.Fprintf(w, "[%-12s] %-16s t=%.3f%ss\n  %s\n", f.Verdict, f.Parameter, f.Start, end, f.Detail)
		for _, e := range f.Evidence {
			fmt.Fprintf(w, "  evidence: %s\n", e)
		}
	}
	if r.Summary[NeedsReview] > 0 {
		fmt.Fprintln(w, "\nneeds_review items could not be proven from cuts/follow-focus data; please confirm manually.")
	}
}
