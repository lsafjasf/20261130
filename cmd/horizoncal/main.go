package main

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"time"

	"horizoncal/internal/align"
	"horizoncal/internal/calibrate"
	"horizoncal/internal/input"
	"horizoncal/internal/model"
	"horizoncal/internal/report"
)

type config struct {
	imuPath, framesPath, outPath, framesOutPath string
	exposureDelayMS, driftWindowMS              float64
	coarseStepMS, fineStepMS, maxClockPPM       float64
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	var c config
	fs := flag.NewFlagSet("horizoncal", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&c.imuPath, "imu", "", "IMU CSV (timestamp_ns,roll_deg)")
	fs.StringVar(&c.framesPath, "frames", "", "video frame CSV")
	fs.StringVar(&c.outPath, "out", "calibration_report.json", "summary JSON path, or - for stdout")
	fs.StringVar(&c.framesOutPath, "frames-out", "calibration_frames.csv", "per-frame CSV path, or - for stdout")
	fs.Float64Var(&c.exposureDelayMS, "exposure-delay-ms", 0, "constant delay from base timestamp to scanout")
	fs.Float64Var(&c.driftWindowMS, "drift-window-ms", 2000, "low-frequency drift window")
	fs.Float64Var(&c.coarseStepMS, "coarse-step-ms", 20, "coarse clock-offset search step")
	fs.Float64Var(&c.fineStepMS, "fine-step-ms", 0.5, "fine clock-offset search step")
	fs.Float64Var(&c.maxClockPPM, "max-clock-error-ppm", 0, "optional clock-rate search limit; 0 keeps scale=1")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if c.imuPath == "" || c.framesPath == "" {
		fmt.Fprintln(stderr, "error: --imu and --frames are required")
		fs.Usage()
		return 2
	}
	if c.outPath == "-" && c.framesOutPath == "-" {
		fmt.Fprintln(stderr, "error: --out and --frames-out cannot both be stdout")
		return 2
	}
	if c.driftWindowMS <= 0 || c.coarseStepMS <= 0 || c.fineStepMS <= 0 {
		fmt.Fprintln(stderr, "error: timing windows and search steps must be positive")
		return 2
	}
	if c.exposureDelayMS < 0 || c.maxClockPPM < 0 {
		fmt.Fprintln(stderr, "error: exposure delay and clock error limit cannot be negative")
		return 2
	}

	imu, err := input.LoadIMU(c.imuPath)
	if err != nil {
		fmt.Fprintf(stderr, "load IMU: %v\n", err)
		return 1
	}
	frames, err := input.LoadFrames(c.framesPath, input.FrameOptions{
		ExposureDelayNS: msToNS(c.exposureDelayMS),
	})
	if err != nil {
		fmt.Fprintf(stderr, "load frames: %v\n", err)
		return 1
	}
	fmt.Fprintf(stderr, "loaded %d IMU samples and %d frames\n", len(imu), len(frames))

	mapping, err := align.EstimateMapping(imu, frames, align.Options{
		CoarseStepNS:     msToNS(c.coarseStepMS),
		FineStepNS:       msToNS(c.fineStepMS),
		MaxScaleErrorPPM: c.maxClockPPM,
	})
	if err != nil {
		fmt.Fprintf(stderr, "align clocks: %v\n", err)
		return 1
	}
	mapped := align.MapFrames(mapping, imu, frames)
	result, err := calibrate.Run(mapped, calibrate.Options{
		DriftWindowNS: msToNS(c.driftWindowMS),
	})
	if err != nil {
		fmt.Fprintf(stderr, "calibrate: %v\n", err)
		return 1
	}
	dropped := 0
	for _, f := range frames {
		dropped += f.DroppedBefore
	}
	rep := report.Build(imu, frames, mapping, mapped, result, report.InputInfo{
		IMUPath: c.imuPath, FramesPath: c.framesPath, ExposureDelayMS: c.exposureDelayMS,
	}, msToNS(c.driftWindowMS))
	if err := report.Validate(rep); err != nil {
		fmt.Fprintf(stderr, "report: %v\n", err)
		return 1
	}

	if err := writeJSON(c.outPath, rep, stdout); err != nil {
		fmt.Fprintf(stderr, "write report: %v\n", err)
		return 1
	}
	if err := writeFrames(c.framesOutPath, result.Rows, stdout); err != nil {
		fmt.Fprintf(stderr, "write frames: %v\n", err)
		return 1
	}

	fmt.Fprintf(stderr,
		"mapping: imu_ns = %d + %.9f*(video_ns-%d), corr=%.4f\n",
		mapping.IMUAtAnchorNS, mapping.Scale, mapping.VideoAnchorNS, mapping.Correlation)
	fmt.Fprintf(stderr,
		"frames: %d valid, %d dropped; RMSE %.4f -> %.4f deg (%.1f%% better)\n",
		rep.Frames.Valid, dropped, rep.PreCalibration.RMSE, rep.PostCalibration.RMSE,
		rep.Comparison.RMSEImprovementPct)
	fmt.Fprintf(stderr, "reports: %s, %s\n", c.outPath, c.framesOutPath)
	return 0
}

func writeJSON(path string, rep report.Report, stdout io.Writer) error {
	if path == "-" {
		return report.WriteJSON(stdout, rep)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return report.WriteJSON(f, rep)
}

func writeFrames(path string, rows []model.Row, stdout io.Writer) error {
	if path == "-" {
		return report.WriteFrames(stdout, rows)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return report.WriteFrames(f, rows)
}

func msToNS(ms float64) int64 {
	return int64(math.Round(ms * float64(time.Millisecond)))
}
