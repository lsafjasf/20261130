package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
)

type pullSpec struct {
	id   string
	time float64
	from float64
	to   float64
}

type frameSpec struct {
	number int
	mark   int
	focal  float64
}

type interval struct {
	from    int
	to      int
	mark    int
	present bool
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "gensample: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	outDir := flag.String("out", "examples", "output directory for generated CSVs")
	flag.Parse()
	if err := os.MkdirAll(*outDir, 0o755); err != nil {
		return err
	}

	pulls := samplePulls()
	focal := map[int]float64{0: 35.0, 1: 34.6, 2: 34.3, 3: 34.1, 4: 33.9, 5: 33.7}
	frames := buildFrames(focal)

	if err := writeLens(filepath.Join(*outDir, "lens.csv")); err != nil {
		return err
	}
	if err := writePulls(filepath.Join(*outDir, "pulls.csv"), pulls); err != nil {
		return err
	}
	if err := writeFrames(filepath.Join(*outDir, "frames.csv"), frames); err != nil {
		return err
	}
	fmt.Printf("wrote lens.csv, pulls.csv and frames.csv to %s\n", *outDir)
	return nil
}

func samplePulls() []pullSpec {
	return []pullSpec{
		{id: "P1", time: 1.0, from: 1.5, to: 2.5},
		{id: "P2", time: 3.0, from: 2.5, to: 1.0},
		{id: "P3", time: 5.0, from: 1.0, to: 5.0},
		{id: "P4", time: 8.0, from: 5.0, to: 3.0},
		{id: "P5", time: 10.52, from: 3.0, to: 1.5},
		{id: "P6", time: 13.0, from: 1.5, to: 1.0},
		{id: "P7", time: 15.0, from: 1.0, to: 2.5},
		{id: "P8", time: 17.0, from: 2.5, to: math.Inf(1)},
		{id: "P9", time: 20.0, from: math.Inf(1), to: 5.0},
		{id: "P10", time: 21.2, from: 5.0, to: 1.5},
	}
}

func buildFrames(focal map[int]float64) []frameSpec {
	frames := make([]frameSpec, 0, 526)
	for number := 0; number <= 525; number++ {
		mark, present := markForFrame(number)
		if !present {
			continue
		}
		frame := frameSpec{number: number, mark: mark}
		if number != 102 {
			frame.focal = focal[mark]
		}
		frames = append(frames, frame)
	}

	for index := range frames {
		number := frames[index].number
		switch {
		case number == 27:
			frames[index].mark = 0 // P1: 1 -> 0 wrong direction, then 0 -> 2 skips a step
			frames[index].focal = focal[0]
		case number == 127 || number == 128:
			frames[index].mark = 2 // P2: old mark 2 lingers before settling on mark 0
			frames[index].focal = focal[2]
		case number == 330:
			frames[index].focal = focal[1] + 1.0 // P6: breathing compensation error on mark 1
		case number == 413 || number == 414:
			frames[index].focal = focal[2] + 0.9 // P7: breathing compensation error on mark 2
		case number == 460:
			frames[index].mark = 99 // unknown focus mark not present in the lens table
		}
	}
	return frames
}

// markForFrame encodes the clean baseline timeline; anomalies are overlaid
// in buildFrames and the absent row models a camera metadata gap.
func markForFrame(number int) (int, bool) {
	intervals := []interval{
		{0, 26, 1, true},
		{27, 74, 2, true},
		{75, 126, 2, true},
		{127, 199, 0, true},
		{200, 261, 3, true},
		{262, 264, 0, false},
		{265, 324, 1, true},
		{325, 374, 1, true},
		{375, 424, 2, true},
		{425, 499, 5, true},
		{500, 525, 4, true},
	}
	for _, entry := range intervals {
		if number >= entry.from && number <= entry.to {
			return entry.mark, entry.present
		}
	}
	return -1, false
}
