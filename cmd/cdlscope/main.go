package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/lsafjasf/20261130"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "cdlscope:", err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) error {
	flags := flag.NewFlagSet("cdlscope", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	inputPath := flags.String("in", "-", "manifest JSON path, or - for stdin")
	outputPath := flags.String("out", "-", "plan JSON path, or - for stdout")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected arguments: %v", flags.Args())
	}

	input, closeInput, err := openInput(*inputPath, stdin)
	if err != nil {
		return err
	}
	defer closeInput()

	manifest, err := cdlscope.ReadManifest(input)
	if err != nil {
		return err
	}
	plan, err := manifest.Plan()
	if err != nil {
		return err
	}

	output, closeOutput, err := openOutput(*outputPath, stdout)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	encodeErr := encoder.Encode(plan)
	closeErr := closeOutput()
	if encodeErr != nil {
		return fmt.Errorf("encode plan: %w", encodeErr)
	}
	if closeErr != nil {
		return closeErr
	}
	if len(plan.Unmatched) > 0 {
		return fmt.Errorf("%d shot(s) left ungraded; see plan.unmatched", len(plan.Unmatched))
	}
	return nil
}

func openInput(path string, stdin io.Reader) (io.Reader, func() error, error) {
	if path == "-" {
		return stdin, func() error { return nil }, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, nil, fmt.Errorf("open input: %w", err)
	}
	return file, file.Close, nil
}

func openOutput(path string, stdout io.Writer) (io.Writer, func() error, error) {
	if path == "-" {
		return stdout, func() error { return nil }, nil
	}
	file, err := os.Create(path)
	if err != nil {
		return nil, nil, fmt.Errorf("create output: %w", err)
	}
	return file, file.Close, nil
}
