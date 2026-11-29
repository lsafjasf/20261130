// Package report renders alignment reports as JSON or human-readable text.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"slatematch/internal/model"
)

// WriteJSON emits the machine-readable report. It is kept free of
// internal pointers: only the structs defined in package model are
// serialized.
func WriteJSON(w io.Writer, r *model.Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// WriteText emits a clipboard-friendly plain-text summary.
func WriteText(w io.Writer, r *model.Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "Slate/sound/camera alignment report (tolerance %ds)\n", r.TimeToleranceS)
	fmt.Fprintf(&b, "generated %s\n\n", r.GeneratedAt.Format("2006-01-02 15:04:05"))

	s := r.Summary
	fmt.Fprintf(&b, "Summary\n")
	fmt.Fprintf(&b, "  slates=%d sound=%d camera=%d\n", s.SlateRows, s.SoundRecords, s.CameraClips)
	fmt.Fprintf(&b, "  high-confidence=%d review=%d duplicate-groups=%d\n",
		s.HighConfidence, s.Review, s.DuplicateGroups)
	fmt.Fprintf(&b, "  pickups=%d missing-sound=%d unmatched-sound=%d unmatched-camera=%d\n\n",
		s.Pickups, s.MissingSound, s.UnmatchedSound, s.UnmatchedCamera)

	writeIdentities(&b, r)

	fmt.Fprintf(&b, "Alignments\n")
	for _, a := range r.Alignments {
		pick := ""
		if a.Pickup {
			pick = " [PICKUP]"
		}
		fmt.Fprintf(&b, "  scene %s take %d%s -> %s/%s, sound=%v shots=%v clips=%v\n",
			a.Scene, a.Take, pick, a.Confidence, a.Status,
			dash(a.SoundIDs), dash(a.ShotIDs), dash(a.ClipIDs))
		for _, is := range a.Issues {
			fmt.Fprintf(&b, "    - %s: %s\n", is.Code, is.Message)
		}
	}

	writeList(&b, "Duplicate take labels", r.DuplicateTakes, func(g model.DuplicateGroup) string {
		return fmt.Sprintf("  [%s] scene %s take %d: %s (%s)",
			g.Source, g.Scene, g.Take, strings.Join(g.Records, ", "), g.Reason)
	})

	fmt.Fprintf(&b, "Pickups (separate list)\n")
	if len(r.Pickups) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, p := range r.Pickups {
		switch p.Kind {
		case "alignment":
			fmt.Fprintf(&b, "  [slate] %s: %s\n", p.AlignmentRef, p.Reason)
		case "sound":
			ref := p.AlignmentRef
			if ref == "" {
				ref = "no slate match"
			}
			fmt.Fprintf(&b, "  [sound] %s (at %s): %s\n", p.SoundID, ref, p.Reason)
		case "clip":
			fmt.Fprintf(&b, "  [camera] %s: %s\n", p.ClipID, p.Reason)
		}
	}

	fmt.Fprintf(&b, "Missing sound (slated but no matching take label)\n")
	if len(r.MissingSound) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, a := range r.MissingSound {
		fmt.Fprintf(&b, "  scene %s take %d (%s)\n", a.Scene, a.Take, strings.Join(a.SlateIDs, ","))
	}

	fmt.Fprintf(&b, "Unmatched sound files\n")
	if len(r.UnmatchedSound) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, snd := range r.UnmatchedSound {
		fmt.Fprintf(&b, "  %s (labeled scene %s take %d)\n", snd.ID(), snd.Scene, snd.Take)
	}

	fmt.Fprintf(&b, "Unmatched camera clips\n")
	if len(r.UnmatchedCamera) == 0 {
		fmt.Fprintf(&b, "  (none)\n")
	}
	for _, c := range r.UnmatchedCamera {
		tag := "no scene/take tag"
		if c.HasTake {
			tag = fmt.Sprintf("tagged scene %s take %d", c.Scene, c.Take)
		}
		fmt.Fprintf(&b, "  %s (shot %s, %s)\n", c.ID(), c.Shot, tag)
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func writeIdentities(b *strings.Builder, r *model.Report) {
	fmt.Fprintf(b, "Layer 1 - scene identities\n")
	for _, sc := range r.Identities.Scenes {
		labels := make([]string, 0, len(sc.Labels))
		for _, l := range sc.Labels {
			labels = append(labels, l.Source+"="+l.Label)
		}
		fmt.Fprintf(b, "  %s (base %s): %s\n", sc.Canonical, sc.Base, strings.Join(labels, " | "))
	}
	fmt.Fprintf(b, "Layer 2 - take identities\n")
	for _, t := range r.Identities.Takes {
		fmt.Fprintf(b, "  scene %s take %d [%s]: slate=%v sound=%v\n",
			t.Scene, t.Take, t.Kind, dash(t.SlateIDs), dash(t.SoundFiles))
	}
	fmt.Fprintf(b, "Layer 3 - shot identities\n")
	for _, sh := range r.Identities.Shots {
		tag := "untagged"
		if sh.HasTag {
			tag = fmt.Sprintf("-> scene %s take %d", sh.LinkedScene, sh.LinkedTake)
		}
		fmt.Fprintf(b, "  %s (%s): clips=%v %s\n", sh.Shot, sh.Camera, dash(sh.Clips), tag)
	}
	b.WriteString("\n")
}

func writeList[T any](b *strings.Builder, title string, items []T, line func(T) string) {
	fmt.Fprintf(b, "%s\n", title)
	if len(items) == 0 {
		fmt.Fprintf(b, "  (none)\n")
		return
	}
	for _, it := range items {
		b.WriteString(line(it) + "\n")
	}
}

func dash(in []string) any {
	if len(in) == 0 {
		return "-"
	}
	return strings.Join(in, ",")
}
