package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"horizoncal/internal/model"
	"horizoncal/internal/report"
)

func TestRunEndToEnd(t *testing.T) {
	dir := t.TempDir()
	imuPath := filepath.Join(dir, "imu.csv")
	framesPath := filepath.Join(dir, "frames.csv")
	outPath := filepath.Join(dir, "report.json")
	framesOut := filepath.Join(dir, "mapped.csv")

	writeSynthetic(t, imuPath, framesPath)
	var stdout, stderr bytes.Buffer
	code := run([]string{
		"--imu", imuPath,
		"--frames", framesPath,
		"--out", outPath,
		"--frames-out", framesOut,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("run exit %d: %s", code, stderr.String())
	}

	b, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	var rep report.Report
	if err := json.Unmarshal(b, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Frames.Count != 597 || rep.Frames.Valid != 597 {
		t.Fatalf("unexpected frame counts: %+v", rep.Frames)
	}
	if rep.Frames.DroppedFrames != 3 || rep.Frames.DropoutEvents != 2 {
		t.Fatalf("unexpected drops: %+v", rep.Frames)
	}
	if got := rep.ClockMapping.IMUAtAnchorNS; math.Abs(float64(got-36_018_000_000)) > 2_000_000 {
		t.Fatalf("clock anchor %d ns", got)
	}
	if rep.PostCalibration.RMSE >= rep.PreCalibration.RMSE*0.25 {
		t.Fatalf("error did not improve: %.4f -> %.4f",
			rep.PreCalibration.RMSE, rep.PostCalibration.RMSE)
	}

	f, err := os.Open(framesOut)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 598 {
		t.Fatalf("mapped CSV has %d rows, want 598", len(rows))
	}
}

func writeSynthetic(t *testing.T, imuPath, framesPath string) {
	t.Helper()
	imuFile, err := os.Create(imuPath)
	if err != nil {
		t.Fatal(err)
	}
	defer imuFile.Close()
	fmt.Fprintln(imuFile, "timestamp_ns,roll_deg")
	const imuStart = int64(30_000_000_000)
	imu := make([]model.IMUSample, 0, 8000)
	for j := 0; j < 8000; j++ {
		tns := imuStart + int64(j)*5_000_000
		ts := float64(tns-imuStart) / 1e9
		roll := 1.8*math.Sin(2*math.Pi*0.33*ts) +
			0.6*math.Sin(2*math.Pi*1.21*ts+0.3) +
			0.2*math.Sin(2*math.Pi*0.081*ts)
		imu = append(imu, model.IMUSample{TimeNS: tns, RollDeg: roll})
		fmt.Fprintf(imuFile, "%d,%.9f\n", tns, roll)
	}

	frameFile, err := os.Create(framesPath)
	if err != nil {
		t.Fatal(err)
	}
	defer frameFile.Close()
	fmt.Fprintln(frameFile, "frame_index,pts_ns,exposure_ns,readout_ns,horizon_deg")
	drops := map[int]bool{100: true, 101: true, 250: true}
	for i := 0; i < 600; i++ {
		if drops[i] {
			continue
		}
		pts := int64(2_000_000_000) + int64(math.Round(float64(i)*33_333_333))
		scanout := pts + 18_000_000
		actual := int64(34_000_000_000) + scanout
		roll, _, ok := interpolate(imu, actual)
		if !ok {
			t.Fatalf("frame %d outside synthetic IMU", i)
		}
		ts := float64(actual-imuStart) / 1e9
		drift := 0.12*math.Sin(2*math.Pi*0.028*ts) + 0.025*math.Sin(2*math.Pi*0.11*ts)
		fmt.Fprintf(frameFile, "%d,%d,18000000,0,%.9f\n", i+1, pts, roll+drift)
	}
}

func interpolate(imu []model.IMUSample, t int64) (float64, int64, bool) {
	for i := 1; i < len(imu); i++ {
		if t <= imu[i].TimeNS {
			a, b := imu[i-1], imu[i]
			f := float64(t-a.TimeNS) / float64(b.TimeNS-a.TimeNS)
			return a.RollDeg + f*(b.RollDeg-a.RollDeg), b.TimeNS - a.TimeNS, true
		}
	}
	return 0, 0, false
}
