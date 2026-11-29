package main

import (
	"flag"
	"fmt"
	"os"

	"focusaudit/internal/align"
	"focusaudit/internal/detect"
	"focusaudit/internal/focusio"
	"focusaudit/internal/report"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "focusaudit: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	pullPath := flag.String("pulls", "", "path to focus-puller event CSV")
	framesPath := flag.String("frames", "", "path to per-frame camera metadata CSV")
	lensPath := flag.String("lens", "", "path to lens step calibration CSV")
	outputPath := flag.String("out", "", "write JSON report to this path (default: stdout)")
	maxGap := flag.Float64("max-gap-s", 0.05, "maximum anchor frame timestamp gap in seconds")
	maxLagFrames := flag.Int("max-lag-frames", 2, "settling lag threshold in frames")
	jsonOnly := flag.Bool("json", false, "emit only the JSON report")
	strict := flag.Bool("strict", false, "exit with code 3 when error-severity findings exist")
	flag.Parse()

	if *pullPath == "" || *framesPath == "" || *lensPath == "" {
		flag.Usage()
		return fmt.Errorf("all of -pulls, -frames and -lens are required")
	}

	pulls, err := readPulls(*pullPath)
	if err != nil {
		return err
	}
	frames, err := readFrames(*framesPath)
	if err != nil {
		return err
	}
	spec, err := readLens(*lensPath)
	if err != nil {
		return err
	}

	output, err := alignAndAudit(pulls, frames, spec, *maxGap, *maxLagFrames)
	if err != nil {
		return err
	}

	if *jsonOnly || *outputPath != "" {
		if err := writeReport(*outputPath, output); err != nil {
			return err
		}
	} else {
		report.WriteText(output, os.Stdout)
	}

	if *strict && hasErrorFinding(output) {
		os.Exit(3)
	}
	return nil
}

func alignAndAudit(pulls []focusio.PullEvent, frames []focusio.Frame, spec focusio.LensSpec, maxGap float64, maxLagFrames int) (report.Output, error) {
	alignment, err := align.Align(pulls, frames, align.Config{MaxGapSeconds: maxGap})
	if err != nil {
		return report.Output{}, err
	}
	detection, err := detect.Run(pulls, frames, spec, alignment, detect.Config{MaxLagFrames: maxLagFrames})
	if err != nil {
		return report.Output{}, err
	}
	return report.Build(spec.Name, alignment.Frames, alignment, detection, maxGap, maxLagFrames), nil
}

func readPulls(path string) ([]focusio.PullEvent, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return focusio.ParsePulls(file)
}

func readFrames(path string) ([]focusio.Frame, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return focusio.ParseFrames(file)
}

func readLens(path string) (focusio.LensSpec, error) {
	file, err := os.Open(path)
	if err != nil {
		return focusio.LensSpec{}, err
	}
	defer file.Close()
	return focusio.ParseLensSpec(file, path)
}

func writeReport(path string, output report.Output) error {
	if path == "" {
		return report.WriteJSON(output, os.Stdout)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	return report.WriteJSON(output, file)
}

func hasErrorFinding(output report.Output) bool {
	for _, finding := range output.Findings {
		if finding.Severity == "error" {
			return true
		}
	}
	return false
}
