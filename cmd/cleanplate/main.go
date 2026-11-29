// Command cleanplate audits delivered VFX frame pairs for textless plates.
// It uses only the Go standard library and never substitutes a blurred or
// erased burn-in for a genuinely clean source.
package main

import (
	"flag"
	"fmt"
	"os"

	"cleanplate/internal/cleanplate"
)

func main() {
	manifestPath := flag.String("manifest", "", "manifest JSON path, or - for stdin")
	root := flag.String("root", "", "base directory for relative frame paths (default: manifest directory)")
	format := flag.String("format", "text", "output format: text|json")
	list := flag.Bool("list", false, "print only shot IDs that must be re-delivered")
	cfg := cleanplate.DefaultConfig()
	flag.Float64Var(&cfg.MaxMAE, "max-mae", cfg.MaxMAE, "maximum acceptable mean absolute RGB error")
	flag.Float64Var(&cfg.MaxChangedFraction, "max-changed", cfg.MaxChangedFraction, "maximum acceptable changed-pixel fraction")
	pixelThreshold := flag.Int("pixel-threshold", int(cfg.PixelThreshold), "per-channel difference counted as a changed pixel (0-255)")
	flag.Parse()

	if *manifestPath == "" {
		fmt.Fprintln(os.Stderr, "usage: cleanplate -manifest manifest.json [-root dir] [-format text|json] [-list]")
		os.Exit(2)
	}
	if *pixelThreshold < 0 || *pixelThreshold > 255 {
		fmt.Fprintln(os.Stderr, "cleanplate: -pixel-threshold must be between 0 and 255")
		os.Exit(2)
	}
	cfg.PixelThreshold = uint8(*pixelThreshold)

	manifest, manifestDir, err := cleanplate.LoadManifest(*manifestPath)
	must(err)
	baseDir := *root
	if baseDir == "" {
		baseDir = manifestDir
	}
	report, err := cleanplate.Audit(manifest, baseDir, cfg)
	must(err)

	if *list {
		if report.Summary.MustRemake == 0 {
			fmt.Println("no shots require clean-plate re-delivery")
		} else {
			for _, id := range report.RemakeIDs {
				fmt.Println(id)
			}
		}
	} else {
		switch *format {
		case "text":
			must(cleanplate.WriteText(os.Stdout, report))
		case "json":
			must(cleanplate.WriteJSON(os.Stdout, report))
		default:
			fmt.Fprintf(os.Stderr, "cleanplate: unknown format %q\n", *format)
			os.Exit(2)
		}
	}
	if report.Summary.MustRemake > 0 {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "cleanplate:", err)
		os.Exit(2)
	}
}
