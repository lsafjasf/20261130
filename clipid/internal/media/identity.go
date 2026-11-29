package media

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Source tags document where each identity field came from.
const (
	SrcContainer    = "container"
	SrcSidecar      = "sidecar"
	SrcDirMeta      = "directory-meta"
	SrcPath         = "path"
	SrcFileModified = "mtime"
	SrcMissing      = "missing"
)

// Field carries one value plus its evidence chain.
type Field struct {
	Value  string `json:"value"`
	Source string `json:"source"`
	Detail string `json:"detail"`
}

// Record is the unique identity of one clip on the offline volume.
type Record struct {
	SourcePath  string     `json:"sourcePath"`
	RelPath     string     `json:"relPath"`
	Size        int64      `json:"size"`
	ModTimeUTC  string     `json:"modTimeUtc"`
	SHA256      string     `json:"sha256"`
	Hash8       string     `json:"hash8"`
	Serial      Field      `json:"serial"`
	ShootDate   Field      `json:"shootDate"` // YYYYMMDD
	Timecode    Field      `json:"timecode"`
	Container   string     `json:"containerBrand"`
	DurationSec float64    `json:"durationSec,omitempty"`
	IdentityKey string     `json:"identityKey"`
	TargetName  string     `json:"targetName"`
	TargetPath  string     `json:"targetPath"`
	Conflicts   []Conflict `json:"conflicts,omitempty"`
	Warnings    []string   `json:"warnings,omitempty"`
}

// Conflict is one detected identity/name collision, never silently renamed.
type Conflict struct {
	Kind        string `json:"kind"`
	OtherPath   string `json:"otherPath,omitempty"`
	Description string `json:"description"`
	Resolution  string `json:"resolution"`
}

// Conflict kinds.
const (
	KindOriginalNameCollision = "original_name_collision"
	KindIdentityCollision     = "identity_collision"
	KindTargetNameCollision   = "target_name_collision"
	KindExactDuplicate        = "exact_duplicate"
	KindWeakIdentity          = "weak_identity"
)

// Options controls identity building.
type Options struct {
	Roots       []string
	Destination string
	ShortHash   int
}

// Build hashes every clip, merges sidecar/container/path evidence and
// assigns deterministic target names.
func Build(tree Tree, opts Options) ([]*Record, error) {
	n := opts.ShortHash
	if n <= 0 {
		n = 8
	}

	parsedSidecars := map[string]Sidecar{}
	for _, sp := range tree.Sidecars {
		s, err := ParseSidecar(sp)
		if err != nil {
			continue
		}
		parsedSidecars[sp] = s
	}

	var out []*Record
	for _, clip := range tree.Clips {
		rec := &Record{SourcePath: clip}
		if rel, err := relToRoots(clip, opts.Roots); err == nil {
			rec.RelPath = rel
		} else {
			rec.RelPath = filepath.Base(clip)
		}
		if fi, err := osStat(clip); err == nil {
			rec.Size = fi.Size()
			rec.ModTimeUTC = fi.ModTime().UTC().Format(time.RFC3339)
		}

		digest, err := HashFile(clip)
		if err != nil {
			return nil, fmt.Errorf("hash %s: %w", clip, err)
		}
		rec.SHA256 = digest
		rec.Hash8 = ShortHash(digest, n)

		container := AnalyzeContainer(clip)
		rec.Container = container.Brand
		rec.DurationSec = container.DurationSec
		if container.ParseError != "" {
			rec.Warnings = append(rec.Warnings, "container: "+container.ParseError)
		}

		mergeEvidence(rec, clip, container, parsedSidecars, tree.Sidecars)
		rec.IdentityKey = buildIdentityKey(rec)
		out = append(out, rec)
	}

	assignTargetNames(out, opts)
	detectConflicts(out)
	sort.SliceStable(out, func(i, j int) bool { return out[i].RelPath < out[j].RelPath })
	return out, nil
}

func mergeEvidence(rec *Record, clip string, container ContainerInfo, sidecars map[string]Sidecar, sidecarPaths []string) {
	dirDates := pathDate(clip)
	nameTC := TimecodeInName(filepath.Base(clip))

	var serials, dates, tcs []Field
	for _, v := range container.Serials {
		serials = append(serials, Field{Value: v.Value, Source: SrcContainer, Detail: v.Key})
	}
	for _, v := range container.Timecodes {
		tcs = append(tcs, Field{Value: v.Value, Source: SrcContainer, Detail: v.Key})
	}
	if !container.Creation.IsZero() {
		dates = append(dates, Field{
			Value:  container.Creation.UTC().Format("20060102"),
			Source: SrcContainer,
			Detail: "mvhd creation",
		})
	}

	for _, sp := range sidecarPaths {
		s := sidecars[sp]
		if !IsSidecarFor(clip, sp) && !isAncestor(sp, clip) {
			continue
		}
		src := SrcSidecar
		if DirectoryMetadataFiles[strings.ToLower(filepath.Base(sp))] {
			src = SrcDirMeta
		}
		tag := filepath.Base(sp)
		for _, v := range s.Serials {
			serials = append(serials, Field{Value: v.Value, Source: src, Detail: tag + ":" + v.Key})
		}
		for _, v := range s.Dates {
			dates = append(dates, Field{Value: v.Value, Source: src, Detail: tag + ":" + v.Key})
		}
		for _, v := range s.Timecodes {
			tcs = append(tcs, Field{Value: v.Value, Source: src, Detail: tag + ":" + v.Key})
		}
	}

	if dirDates != "" {
		dates = append(dates, Field{Value: dirDates, Source: SrcPath, Detail: "date directory"})
	}
	if nameTC != "" {
		tcs = append(tcs, Field{Value: nameTC, Source: SrcPath, Detail: "file name"})
	}
	if rec.ModTimeUTC != "" {
		if d := rec.ModTimeUTC[:10]; strings.Contains(rec.ModTimeUTC, "-") {
			dates = append(dates, Field{Value: strings.ReplaceAll(d, "-", ""), Source: SrcFileModified, Detail: "mtime"})
		}
	}

	rec.Serial = pickField(serials, "NOSN", "device serial")
	rec.ShootDate = pickField(dates, "NODATE", "shoot date")
	rec.Timecode = pickField(tcs, "NOTC", "timecode")
}

func pickField(candidates []Field, missing, label string) Field {
	if len(candidates) == 0 {
		return Field{Value: missing, Source: SrcMissing, Detail: label}
	}
	rank := map[string]int{SrcContainer: 0, SrcSidecar: 1, SrcDirMeta: 2, SrcPath: 3, SrcFileModified: 4}
	best := candidates[0]
	for _, c := range candidates[1:] {
		if rank[c.Source] < rank[best.Source] {
			best = c
		}
	}
	return best
}

func buildIdentityKey(rec *Record) string {
	return strings.Join([]string{
		sanitizeToken(rec.Serial.Value),
		rec.ShootDate.Value,
		compactTimecode(rec.Timecode.Value),
		rec.SHA256,
	}, "|")
}

// SanitizedName pieces used by the migration naming scheme.
func sanitizeToken(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 32)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.Trim(b.String(), "_")
	if out == "" {
		return "UNKNOWN"
	}
	return out
}

func compactTimecode(tc string) string {
	if tc == "" || tc == "NOTC" {
		return "NOTC"
	}
	var b strings.Builder
	for _, r := range tc {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if len(s) == 8 { // HHMMSSFF
		return s
	}
	if len(s) >= 8 {
		return s[:8]
	}
	return "NOTC"
}

func pathDate(path string) string {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if d := NormalizeDate(part); d != "" {
			return d
		}
	}
	return ""
}

func isAncestor(metaPath, clip string) bool {
	dir := filepath.Dir(clip)
	metaDir := filepath.Dir(metaPath)
	rel, err := filepath.Rel(metaDir, dir)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

func relToRoots(path string, roots []string) (string, error) {
	var best string
	for _, root := range roots {
		abs, _ := filepath.Abs(root)
		if rel, err := filepath.Rel(abs, path); err == nil {
			if best == "" || len(rel) < len(best) {
				best = rel
			}
		}
	}
	if best == "" {
		return "", fmt.Errorf("no root contains %s", path)
	}
	return best, nil
}
