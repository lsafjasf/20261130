// clipid rebuilds unique clip identities after camera clip counters restart
// (for example after a battery swap) and produces a migration plan that
// never relies on random suffixes or overwrites.
package main

import (
	"flag"
	"fmt"
	"os"

	"clipid/internal/media"
	"clipid/internal/migrate"
	"clipid/internal/report"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "clipid:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return fmt.Errorf("subcommand required")
	}
	switch args[0] {
	case "scan", "manifest", "plan":
		return scanCmd(args[0], args[1:])
	case "apply":
		return applyCmd(args[1:])
	case "help", "-h", "--help":
		usage()
		return nil
	default:
		usage()
		return fmt.Errorf("unknown subcommand %q", args[0])
	}
}

type commonFlags struct {
	roots   stringSlice
	dest    string
	out     string
	format  string
	hashLen int
}

func parseCommon(name string, args []string) (*flag.FlagSet, *commonFlags) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	cf := &commonFlags{}
	fs.Var(&cf.roots, "root", "media tree root (repeatable); defaults to current directory")
	fs.StringVar(&cf.dest, "dest", "migrated", "migration destination directory used in the plan")
	fs.StringVar(&cf.out, "out", "", "write output here instead of stdout")
	fs.StringVar(&cf.format, "format", "json", "output format: json or text")
	fs.IntVar(&cf.hashLen, "hash-len", 8, "initial SHA-256 prefix length for names")
	return fs, cf
}

func scanCmd(_ string, args []string) error {
	fs, cf := parseCommon("scan", args)
	if err := fs.Parse(args); err != nil {
		return err
	}
	roots := cf.roots
	if len(roots) == 0 {
		roots = []string{"."}
	}
	tree, err := media.Scan(roots)
	if err != nil {
		return err
	}
	records, err := media.Build(tree, media.Options{Roots: roots, Destination: cf.dest, ShortHash: cf.hashLen})
	if err != nil {
		return err
	}
	manifest := report.BuildManifest(roots, cf.dest, records)
	return writeOutput(cf, manifest)
}

func applyCmd(args []string) error {
	fs := flag.NewFlagSet("apply", flag.ContinueOnError)
	var roots stringSlice
	var dest, journal string
	var dryRun bool
	fs.Var(&roots, "root", "media tree root (repeatable)")
	fs.StringVar(&dest, "dest", "migrated", "migration destination directory")
	fs.StringVar(&journal, "journal", "clipid-journal.jsonl", "append-only operation journal")
	fs.BoolVar(&dryRun, "dry-run", true, "report planned actions without touching files")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if len(roots) == 0 {
		roots = []string{"."}
	}
	tree, err := media.Scan(roots)
	if err != nil {
		return err
	}
	records, err := media.Build(tree, media.Options{Roots: roots, Destination: dest})
	if err != nil {
		return err
	}
	if dryRun {
		fmt.Printf("dry-run: %d clips analyzed; re-run with -dry-run=false to copy into %s\n", len(records), dest)
		for _, r := range records {
			fmt.Printf("PLAN %s -> %s\n", r.RelPath, r.TargetPath)
		}
		return nil
	}
	res, err := migrate.Apply(records, journal)
	if err != nil {
		return err
	}
	fmt.Printf("applied: copied=%d skipped_duplicates=%d blocked=%d journal=%s\n",
		res.Copied, res.Skipped, res.Blocked, journal)
	if res.Blocked > 0 {
		return fmt.Errorf("%d blocked entries remain; inspect the manifest before retrying", res.Blocked)
	}
	return nil
}

func writeOutput(cf *commonFlags, manifest report.Manifest) error {
	w := os.Stdout
	if cf.out != "" {
		f, err := os.Create(cf.out)
		if err != nil {
			return err
		}
		defer f.Close()
		w = f
	}
	switch cf.format {
	case "json":
		return report.WriteJSON(w, manifest)
	case "text":
		return report.WriteText(w, manifest)
	default:
		return fmt.Errorf("unknown format %q", cf.format)
	}
}

type stringSlice []string

func (s *stringSlice) String() string { return fmt.Sprint([]string(*s)) }

func (s *stringSlice) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func usage() {
	fmt.Fprint(os.Stderr, `clipid - deterministic camera-clip identity and migration tool

Identity = device serial + shoot-date directory + start timecode + SHA-256.
Names are deterministic; collisions extend the hash prefix, never random suffixes.

Usage:
  clipid scan -root DIR [-root DIR2] [-dest migrated] [-format json|text] [-out manifest.json]
  clipid apply -root DIR [-dest migrated] [-journal journal.jsonl] [-dry-run=false]
  clipid help

Conflict kinds reported:
  original_name_collision  same file name in separate date/device paths
  identity_collision       same serial/date/timecode evidence across clips
  exact_duplicate          byte-identical SHA-256, safe dedupe candidate
  target_name_collision    unresolved slot collision (blocks apply)
  weak_identity            missing serial/date/timecode, hash carries identity
`)
}
