package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"vfxpull/internal/output"
	"vfxpull/internal/pull"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("vfxpull", flag.ContinueOnError)
	flags.SetOutput(stderr)
	inputPath := flags.String("input", "", "manifest JSON path, or - for stdin")
	format := flags.String("format", "json", "output format: json, timeline-csv, pull-csv, keys-csv")
	outputPath := flags.String("out", "", "output path, or - for stdout")
	strict := flags.Bool("strict", false, "reject unknown JSON fields")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "Usage: vfxpull -input manifest.json [-format json|timeline-csv|pull-csv|keys-csv] [-out path]")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if flags.NArg() != 0 {
		fmt.Fprintf(stderr, "vfxpull: unexpected arguments: %v\n", flags.Args())
		return 2
	}
	if *inputPath == "" {
		flags.Usage()
		return 2
	}

	reader, closeInput, err := openInput(*inputPath, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "vfxpull: %v\n", err)
		return 1
	}
	defer closeInput()

	manifest, err := decodeManifest(reader, *strict)
	if err != nil {
		fmt.Fprintf(stderr, "vfxpull: decode manifest: %v\n", err)
		return 1
	}
	report, err := pull.Generate(manifest)
	if err != nil {
		fmt.Fprintf(stderr, "vfxpull: %v\n", err)
		return 1
	}
	selectedFormat := strings.ToLower(*format)
	switch selectedFormat {
	case "csv":
		selectedFormat = "timeline-csv"
	case "pull":
		selectedFormat = "pull-csv"
	case "keys":
		selectedFormat = "keys-csv"
	}
	if selectedFormat != "json" && selectedFormat != "timeline-csv" &&
		selectedFormat != "pull-csv" && selectedFormat != "keys-csv" {
		fmt.Fprintf(stderr, "vfxpull: unknown format %q\n", *format)
		return 2
	}

	writer, closeOutput, err := openOutput(*outputPath, stdout)
	if err != nil {
		fmt.Fprintf(stderr, "vfxpull: %v\n", err)
		return 1
	}
	if selectedFormat == "json" {
		err = output.WriteJSON(writer, report)
	} else {
		err = output.WriteCSV(writer, report, selectedFormat)
	}
	closeErr := closeOutput()
	if err != nil {
		fmt.Fprintf(stderr, "vfxpull: write output: %v\n", err)
		return 1
	}
	if closeErr != nil {
		fmt.Fprintf(stderr, "vfxpull: close output: %v\n", closeErr)
		return 1
	}
	for _, warning := range report.Warnings {
		if warning.ShotID == "" {
			fmt.Fprintf(stderr, "warning: %s: %s\n", warning.Code, warning.Message)
		} else {
			fmt.Fprintf(stderr, "warning: %s: %s: %s\n", warning.Code, warning.ShotID, warning.Message)
		}
	}
	return 0
}

func decodeManifest(reader io.Reader, strict bool) (pull.Manifest, error) {
	var manifest pull.Manifest
	decoder := json.NewDecoder(reader)
	if strict {
		decoder.DisallowUnknownFields()
	}
	if err := decoder.Decode(&manifest); err != nil {
		return pull.Manifest{}, err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return pull.Manifest{}, fmt.Errorf("input contains more than one JSON value")
		}
		return pull.Manifest{}, err
	}
	return manifest, nil
}

func openInput(path string, stdin io.Reader) (io.Reader, func() error, error) {
	if path == "-" {
		return stdin, func() error { return nil }, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, err
	}
	return file, file.Close, nil
}

func openOutput(path string, stdout io.Writer) (io.Writer, func() error, error) {
	if path == "" || path == "-" {
		return stdout, func() error { return nil }, nil
	}
	file, err := os.Create(path)
	if err != nil {
		return nil, nil, err
	}
	return file, file.Close, nil
}
