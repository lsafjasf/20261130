package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/lsafjasf/20261130/mhl"
)

const version = "1.0.0"

type stringList []string

func (values *stringList) String() string {
	return strings.Join(*values, ",")
}

func (values *stringList) Set(value string) error {
	*values = append(*values, value)
	return nil
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(run(ctx, os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("mhlverify", flag.ContinueOnError)
	flags.SetOutput(stderr)
	manifestFlag := flags.String("manifest", "", "ASC MHL file or directory containing manifests")
	copyFlag := flags.String("copy", "", "copied media root")
	jsonOutput := flags.Bool("json", false, "write the complete report as JSON")
	output := flags.String("output", "", "atomically write the JSON report to this file")
	workers := flags.Int("workers", 0, "parallel hash workers (default: up to 8)")
	noFollow := flags.Bool("no-follow-references", false, "do not load manifests referenced by other manifests")
	includeMetadata := flags.Bool("include-metadata", false, "include ascmhl metadata directories in the copied tree")
	verbose := flags.Bool("verbose", false, "print manifest sources and transfer-chain counts")
	showVersion := flags.Bool("version", false, "print version")
	var excludes stringList
	var extraHashes stringList
	flags.Var(&excludes, "exclude", "relative path, prefix, or basename to skip (repeatable)")
	flags.Var(&extraHashes, "hash", "additional standard-library hash to compute (repeatable)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: mhlverify [options] <manifest-or-dir> <copied-root>")
		fmt.Fprintln(stderr, "\nVerify a copied media tree against ASC MHL relative paths, sizes,")
		fmt.Fprintln(stderr, "and hashes. Case is never folded during matching.")
		fmt.Fprintln(stderr, "\nOptions:")
		flags.PrintDefaults()
	}

	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, version)
		return 0
	}

	positional := flags.Args()
	if len(positional) > 2 {
		fmt.Fprintln(stderr, "error: at most two positional arguments are allowed")
		flags.Usage()
		return 2
	}
	manifestSource := *manifestFlag
	copyRoot := *copyFlag
	if len(positional) > 0 && manifestSource == "" {
		manifestSource = positional[0]
	}
	if len(positional) > 1 && copyRoot == "" {
		copyRoot = positional[1]
	}
	if manifestSource == "" || copyRoot == "" {
		fmt.Fprintln(stderr, "error: both manifest and copy root are required")
		flags.Usage()
		return 2
	}

	if !*includeMetadata {
		excludes = append(excludes, "ascmhl", "asc-mhl", ".ascmhl")
	}
	if *output != "" {
		if relative, ok := relativeIfWithin(copyRoot, *output); ok {
			excludes = append(excludes, relative)
		}
	}
	report, err := mhl.VerifyWithOptions(ctx, manifestSource, copyRoot, mhl.VerifyOptions{
		Workers:              *workers,
		AdditionalAlgorithms: extraHashes,
		ExcludePaths:         excludes,
		NoFollowReferences:   *noFollow,
	})
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 2
	}

	reportJSON, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(stderr, "error: encode report: %v\n", err)
		return 2
	}
	reportJSON = append(reportJSON, '\n')
	if *output != "" {
		if err := writeFileAtomic(*output, reportJSON); err != nil {
			fmt.Fprintf(stderr, "error: write report: %v\n", err)
			return 2
		}
	}

	if *jsonOutput {
		if _, err := stdout.Write(reportJSON); err != nil {
			fmt.Fprintf(stderr, "error: write JSON: %v\n", err)
			return 2
		}
	} else {
		printHumanReport(stdout, report, *verbose)
	}
	if report.OK {
		return 0
	}
	return 1
}

func relativeIfWithin(root, filename string) (string, bool) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	fileAbs, err := filepath.Abs(filename)
	if err != nil {
		return "", false
	}
	relative, err := filepath.Rel(rootAbs, fileAbs)
	if err != nil || relative == "." || relative == ".." ||
		strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	return filepath.ToSlash(relative), true
}

func printHumanReport(out io.Writer, report *mhl.Report, verbose bool) {
	fmt.Fprintf(out, "status: %s\n", strings.ToUpper(report.Status))
	fmt.Fprintf(
		out,
		"manifest: %d record(s), %d unique path(s), %d unique chain link(s), %d duplicate link(s)\n",
		report.Manifest.RawEntries,
		report.Manifest.UniquePaths,
		report.Manifest.UniqueLinks,
		report.Manifest.DuplicateLinks,
	)
	fmt.Fprintf(out, "copy: %d file(s)\n", report.Copy.FileCount)
	fmt.Fprintf(
		out,
		"verified: %d, missing: %d, extra: %d, changed: %d, unverified: %d, unreadable: %d\n",
		report.Summary.Verified,
		report.Summary.Missing,
		report.Summary.Extra,
		report.Summary.Changed,
		report.Summary.Unverified,
		report.Summary.Unreadable,
	)
	if report.Summary.CaseCollisions > 0 {
		fmt.Fprintf(out, "case collisions: %d (exact paths remain distinct)\n", report.Summary.CaseCollisions)
	}
	if report.Summary.Warnings > 0 {
		fmt.Fprintf(out, "warnings: %d\n", report.Summary.Warnings)
	}
	if verbose {
		for _, source := range report.Manifest.Files {
			fmt.Fprintf(out, "manifest source: %s\n", source)
		}
	}

	printFindings(out, "missing", report.Missing)
	printFindings(out, "extra", report.Extra)
	printFindings(out, "changed", report.Changed)
	printFindings(out, "unverified", report.Unverified)
	printFindings(out, "unreadable", report.Unreadable)

	for _, collision := range report.CaseCollisions {
		fmt.Fprintf(out, "case collision: %s\n", strings.Join(collision.Paths, " <=> "))
	}
	for _, issue := range report.ScanIssues {
		fmt.Fprintf(out, "scan issue: %s: %s\n", issue.RelativePath, issue.Error)
	}
	for _, warning := range report.Warnings {
		fmt.Fprintf(out, "warning: %s\n", warning)
	}
}

func printFindings(out io.Writer, label string, findings []mhl.Finding) {
	if len(findings) == 0 {
		return
	}
	fmt.Fprintf(out, "%s (%d):\n", label, len(findings))
	for _, finding := range findings {
		suffix := ""
		if len(finding.Reasons) > 0 {
			suffix = " [" + strings.Join(finding.Reasons, "; ") + "]"
		}
		if len(finding.CaseAliases) > 0 {
			suffix += " (case alias: " + strings.Join(finding.CaseAliases, ", ") + ")"
		}
		fmt.Fprintf(out, "  %s%s\n", finding.RelativePath, suffix)
	}
}

func writeFileAtomic(filename string, data []byte) error {
	directory := filepath.Dir(filename)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(directory, "."+filepath.Base(filename)+".tmp-*")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName)

	if err := temp.Chmod(0o644); err != nil {
		temp.Close()
		return err
	}
	if _, err := temp.Write(data); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, filename)
}
