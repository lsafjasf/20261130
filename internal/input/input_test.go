package input

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadFramesAppliesScanoutDelayAndDetectsDrop(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "frames.csv")
	data := `frame_index,pts_ns,exposure_ns,readout_ns,horizon_deg
1,1000000000,16000000,4000000,0.1
2,1033333333,16000000,4000000,0.2
4,1100000000,16000000,4000000,0.3
`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	frames, err := LoadFrames(path, FrameOptions{ExposureDelayNS: 2_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := frames[0].ScanoutNS, int64(1_022_000_000); got != want {
		t.Fatalf("scanout = %d, want %d", got, want)
	}
	if !frames[2].GapBefore || frames[2].DroppedBefore != 1 {
		t.Fatalf("drop not detected: %+v", frames[2])
	}
}

func TestLoadIMUHeaderless200Hz(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "imu.csv")
	data := "0,0\n5000000,0.1\n10000000,0.2\n"
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	imu, err := LoadIMU(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(imu) != 3 || imu[1].TimeNS != 5_000_000 {
		t.Fatalf("unexpected samples: %+v", imu)
	}
}
