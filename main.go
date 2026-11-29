package main

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(runCLI(os.Args[1:], os.Stdout, os.Stderr))
}

func runCLI(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("transitionguard", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		inPath    string
		outPath   string
		format    string
		demo      bool
		settle    bool
		maxSettle int
	)
	fs.StringVar(&inPath, "in", "", "scenario JSON path (omit for built-in demo)")
	fs.StringVar(&outPath, "out", "-", "report path, or - for standard output")
	fs.StringVar(&format, "format", "", "json or text (default: text for demo, json for -in)")
	fs.BoolVar(&demo, "demo", false, "run the built-in simultaneous-trigger scenario")
	fs.BoolVar(&settle, "settle", true, "advance idle frames until the queue drains")
	fs.IntVar(&maxSettle, "max-settle", 0, "maximum settling frames (default 10000)")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() > 0 && inPath == "" {
		inPath = fs.Arg(0)
	}
	if demo {
		inPath = ""
	}

	settleSet := false
	maxSettleSet := false
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "settle":
			settleSet = true
		case "max-settle":
			maxSettleSet = true
		}
	})

	sc := demoScenario()
	usedDemo := inPath == ""
	if !usedDemo {
		var err error
		sc, err = loadScenario(inPath)
		if err != nil {
			fmt.Fprintf(stderr, "transitionguard: %v\n", err)
			return 2
		}
	}

	opts := RunOptions{Settle: settle, MaxSettleFrames: maxSettle}
	if sc.Settle != nil && !settleSet {
		opts.Settle = *sc.Settle
	}
	if sc.MaxSettleFrames > 0 && !maxSettleSet {
		opts.MaxSettleFrames = sc.MaxSettleFrames
	}

	report, err := runScenario(sc, opts)
	if err != nil {
		fmt.Fprintf(stderr, "transitionguard: %v\n", err)
		return 2
	}
	if format == "" {
		if usedDemo {
			format = "text"
		} else {
			format = "json"
		}
	}

	out := stdout
	var file *os.File
	if outPath != "" && outPath != "-" {
		file, err = os.Create(outPath)
		if err != nil {
			fmt.Fprintf(stderr, "transitionguard: %v\n", err)
			return 2
		}
		defer file.Close()
		out = file
	}

	switch format {
	case "json":
		err = writeJSON(out, report)
	case "text":
		err = writeText(out, report)
	default:
		fmt.Fprintf(stderr, "transitionguard: unknown format %q (want json or text)\n", format)
		return 2
	}
	if err != nil {
		fmt.Fprintf(stderr, "transitionguard: %v\n", err)
		return 2
	}
	if report.Summary.BlackFrames > 0 {
		return 1
	}
	return 0
}
