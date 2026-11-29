// Command safeframeaudit determines whether field-monitor safety frames and
// center marks were baked into proxy pixels. It combines temporal stability,
// overlay color matching, and recording metadata, and requires the geometry to
// be absent from matched camera originals before calling a bake.
package main

import (
	"flag"
	"fmt"
	"os"

	"safeframe/internal/safeframe"
)

func main() {
	manifestPath := flag.String("manifest", "", "manifest JSON path, or - for stdin")
	root := flag.String("root", "", "base directory for relative paths (default: manifest directory)")
	format := flag.String("format", "text", "output format: text|json")
	list := flag.Bool("list", false, "print only affected clip IDs")
	cfg := safeframe.DefaultConfig()
	flag.IntVar(&cfg.ColorTolerance, "color-tolerance", cfg.ColorTolerance,
		"per-channel overlay color match tolerance (0-255)")
	flag.IntVar(&cfg.StabilityTolerance, "stability-tolerance", cfg.StabilityTolerance,
		"per-channel temporal spread counted as stable (0-255)")
	flag.Float64Var(&cfg.MinStableFraction, "min-stable", cfg.MinStableFraction,
		"minimum stable fraction of overlay-color pixels")
	flag.Float64Var(&cfg.MinPersistentFraction, "min-persistent", cfg.MinPersistentFraction,
		"minimum fraction of samples containing the component")
	flag.Float64Var(&cfg.MinMotionFraction, "min-motion", cfg.MinMotionFraction,
		"minimum inter-frame pixel-change fraction proving scene motion")
	flag.IntVar(&cfg.MinLinePixels, "min-line-pixels", cfg.MinLinePixels,
		"minimum straight run length recognized as a line")
	flag.Float64Var(&cfg.MinOverlapFraction, "min-overlap", cfg.MinOverlapFraction,
		"proxy/original color-mask overlap above which content is treated as real")
	flag.IntVar(&cfg.MinSamples, "min-samples", cfg.MinSamples,
		"minimum decodable samples per side for a verdict")
	flag.Parse()

	if *manifestPath == "" {
		fmt.Fprintln(os.Stderr,
			"usage: safeframeaudit -manifest manifest.json [-root dir] [-format text|json] [-list]")
		os.Exit(2)
	}

	manifest, manifestDir, err := safeframe.LoadManifest(*manifestPath)
	must(err)
	baseDir := *root
	if baseDir == "" {
		baseDir = manifestDir
	}
	report, err := safeframe.Audit(manifest, baseDir, cfg)
	must(err)

	if *list {
		if len(report.Affected) == 0 {
			fmt.Println("no clips show a baked monitor overlay")
		}
		for _, id := range report.Affected {
			fmt.Println(id)
		}
	} else {
		switch *format {
		case "text":
			must(safeframe.WriteText(os.Stdout, report))
		case "json":
			must(safeframe.WriteJSON(os.Stdout, report))
		default:
			fmt.Fprintf(os.Stderr, "safeframeaudit: unknown format %q\n", *format)
			os.Exit(2)
		}
	}
	if report.Summary.Baked > 0 {
		os.Exit(1)
	}
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "safeframeaudit:", err)
		os.Exit(2)
	}
}
