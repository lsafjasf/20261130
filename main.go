package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"dkalign/internal/dk"
)

func main() {
	var (
		mode      = flag.String("mode", "aligned", "view: raw or aligned")
		format    = flag.String("format", "text", "output: text or json")
		outPath   = flag.String("out", "", "write output to this file")
		edgeRatio = flag.Float64("edge-ratio", 0.20, "edge-flicker relative jump threshold")
		edgeMin   = flag.Int("edge-min", 2, "edge-flicker minimum pixel jump")
	)
	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(),
			"usage: dkalign [flags] [input.json]\n\n")
		flag.PrintDefaults()
	}
	flag.Parse()

	selected := dk.Raw
	switch strings.ToLower(*mode) {
	case "raw", "inspect":
		selected = dk.Raw
	case "aligned", "align", "repair":
		selected = dk.Aligned
	default:
		fail(fmt.Errorf("unknown mode %q (want raw or aligned)", *mode))
	}
	if *format != "text" && *format != "json" {
		fail(fmt.Errorf("unknown format %q (want text or json)", *format))
	}

	var (
		in  io.Reader = os.Stdin
		err error
	)
	if flag.NArg() > 0 {
		file, openErr := os.Open(flag.Arg(0))
		if openErr != nil {
			fail(openErr)
		}
		defer file.Close()
		in = file
	}

	report, err := dk.Load(in)
	if err != nil {
		fail(err)
	}
	opt := dk.DefaultOptions(selected)
	opt.EdgeFlickerRatio = *edgeRatio
	opt.EdgeFlickerMinPixels = *edgeMin
	report = dk.AnalyzeWithOptions(report, opt)

	var out io.Writer = os.Stdout
	var file *os.File
	if *outPath != "" {
		file, err = os.Create(*outPath)
		if err != nil {
			fail(err)
		}
		defer file.Close()
		out = file
	}
	if *format == "json" {
		err = dk.WriteJSON(out, report)
	} else {
		err = dk.WriteText(out, report)
	}
	if err != nil {
		fail(err)
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "dkalign:", err)
	os.Exit(1)
}
