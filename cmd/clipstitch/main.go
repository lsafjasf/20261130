package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"clipstitch/internal/clipmerge"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "clipstitch:", err)
		os.Exit(1)
	}
}

func run() error {
	var (
		manifestPath = flag.String("manifest", "", "input JSON manifest, or - for stdin")
		outPath      = flag.String("out", "-", "JSON report path, or - for stdout")
		writePath    = flag.String("write", "", "materialize the continuous asset at this path")
		root         = flag.String("root", ".", "base directory for relative clip paths")
		check        = flag.Bool("check", false, "verify source sizes and SHA-256 probes before planning")
		force        = flag.Bool("force", false, "replace an existing -write output")
		compact      = flag.Bool("compact", false, "emit compact JSON")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "Usage: clipstitch -manifest FILE [options]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *manifestPath == "" {
		flag.Usage()
		return fmt.Errorf("-manifest is required")
	}
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flag.Args())
	}
	m, err := readManifest(*manifestPath)
	if err != nil {
		return err
	}
	if *check || *writePath != "" {
		if err := clipmerge.VerifySources(m, *root); err != nil {
			return fmt.Errorf("source verification failed: %w", err)
		}
	}
	report, err := clipmerge.Build(m)
	if err != nil {
		return err
	}
	if err := writeReport(*outPath, report, *compact); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "clips=%d frames=%d bytes=%d contiguous=%t boundaries=%d\n",
		len(report.NewClips), report.Asset.Frames, report.Asset.Bytes,
		report.Asset.Contiguous, len(report.Boundaries))
	if *writePath != "" {
		hash, err := clipmerge.Materialize(report, *root, *writePath, *force)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "wrote %s sha256=%s\n", *writePath, hash)
	}
	return nil
}

func readManifest(path string) (*clipmerge.Manifest, error) {
	var (
		r   io.Reader
		f   *os.File
		err error
	)
	if path == "-" {
		r = os.Stdin
	} else {
		f, err = os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open manifest: %w", err)
		}
		defer f.Close()
		r = f
	}
	m, err := clipmerge.LoadManifest(r)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func writeReport(path string, report *clipmerge.Report, compact bool) error {
	var (
		data []byte
		err  error
	)
	if compact {
		data, err = json.Marshal(report)
	} else {
		data, err = json.MarshalIndent(report, "", "  ")
	}
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	data = append(data, '\n')
	if path == "-" {
		_, err = os.Stdout.Write(data)
		return err
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".clipstitch-report-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = tmp.Close()
			_ = os.Remove(name)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, abs); err != nil {
		return err
	}
	ok = true
	return nil
}
