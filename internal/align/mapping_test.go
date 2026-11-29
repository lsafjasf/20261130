package align

import (
	"math"
	"testing"

	"horizoncal/internal/model"
)

func TestEstimateMappingWithIndependentStartAndDrops(t *testing.T) {
	const (
		imuStartNS     = int64(30_000_000_000)
		videoStartNS   = int64(2_000_000_000)
		scanoutDelayNS = int64(18_000_000)
	)
	imu := make([]model.IMUSample, 0, 7000)
	for j := 0; j < 7000; j++ {
		tns := imuStartNS + int64(j)*5_000_000
		ts := float64(tns-imuStartNS) / 1e9
		roll := 1.7*math.Sin(2*math.Pi*0.37*ts) +
			0.8*math.Sin(2*math.Pi*1.13*ts+0.4) +
			0.3*math.Sin(2*math.Pi*0.071*ts)
		imu = append(imu, model.IMUSample{TimeNS: tns, RollDeg: roll})
	}

	// Video PTS is deliberately in another clock domain. Frames 40..42 are
	// missing and PTS gaps are used instead of assuming a fixed frame step.
	drops := map[int]bool{40: true, 41: true, 42: true, 90: true}
	frames := make([]model.Frame, 0, 600)
	for i := 0; i < 600; i++ {
		if drops[i] {
			continue
		}
		pts := videoStartNS + int64(math.Round(float64(i)*33_333_333.0))
		scanout := pts + scanoutDelayNS
		actualIMU := int64(34_000_000_000) + scanout
		roll, _, ok := RollAt(imu, actualIMU)
		if !ok {
			t.Fatalf("synthetic frame %d outside IMU log", i)
		}
		ts := float64(actualIMU-imuStartNS) / 1e9
		drift := 0.08 * math.Sin(2*math.Pi*0.025*ts)
		frames = append(frames, model.Frame{
			Index: i + 1, PTSNS: pts, ScanoutNS: scanout,
			HorizonDeg: roll + drift,
		})
	}

	m, err := EstimateMapping(imu, frames, Options{
		CoarseStepNS: 20_000_000, FineStepNS: 500_000,
	})
	if err != nil {
		t.Fatal(err)
	}
	wantAnchor := int64(36_018_000_000)
	if diff := m.IMUAtAnchorNS - wantAnchor; diff < -1_000_000 || diff > 1_000_000 {
		t.Fatalf("anchor error %d ns, mapping=%+v", diff, m)
	}
	if math.Abs(m.Scale-1) > 1e-9 {
		t.Fatalf("unexpected scale: %v", m.Scale)
	}
	if m.Correlation < 0.9 {
		t.Fatalf("correlation too low: %v", m.Correlation)
	}
}
