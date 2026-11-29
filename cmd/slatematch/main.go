// Command slatematch aligns continuity-report slates, sound files and
// camera clips using their scene/take/shot numbering.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"slatematch/internal/align"
	"slatematch/internal/parse"
	"slatematch/internal/report"
)

func main() {
	dir := flag.String("dir", "testdata", "directory containing slate.csv, sound.csv, camera.csv")
	slatePath := flag.String("slate", "", "override path to continuity-report CSV")
	soundPath := flag.String("sound", "", "override path to sound CSV")
	cameraPath := flag.String("camera", "", "override path to camera CSV")
	outJSON := flag.String("json", "", "write JSON report to this path (default: stdout summary only)")
	outText := flag.String("text", "", "write human-readable report to this path")
	tol := flag.Duration("tol", 4*time.Minute, "timestamp corroboration tolerance (e.g. 4m, 90s)")
	flag.Parse()

	sp := orDefault(*slatePath, *dir, "slate.csv")
	np := orDefault(*soundPath, *dir, "sound.csv")
	cp := orDefault(*cameraPath, *dir, "camera.csv")

	slates, sounds, clips, err := parse.LoadAll(sp, np, cp)
	if err != nil {
		fatal(err)
	}

	r := align.NewEngine(*tol).Run(slates, sounds, clips)
	r.GeneratedAt = time.Now().UTC()

	if *outJSON != "" {
		if err := writeFile(*outJSON, func(f *os.File) error { return report.WriteJSON(f, r) }); err != nil {
			fatal(err)
		}
		fmt.Printf("JSON report written to %s\n", *outJSON)
	}
	if *outText != "" {
		if err := writeFile(*outText, func(f *os.File) error { return report.WriteText(f, r) }); err != nil {
			fatal(err)
		}
		fmt.Printf("Text report written to %s\n", *outText)
	}
	if *outJSON == "" && *outText == "" {
		if err := report.WriteText(os.Stdout, r); err != nil {
			fatal(err)
		}
	}
}

func orDefault(override, dir, name string) string {
	if override != "" {
		return override
	}
	return filepath.Join(dir, name)
}

func writeFile(path string, fn func(*os.File) error) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return fn(f)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "slatematch:", err)
	os.Exit(1)
}
