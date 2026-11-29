package fan

import (
	"math"
	"math/rand"
	"testing"
	"time"
)

func TestAnalyzeSeparatesFanAndSpeech(t *testing.T) {
	const (
		sampleRate = 16000
		duration   = 10.0
	)
	samples := syntheticInterview(sampleRate, duration)
	report, err := Analyze(samples, sampleRate, Options{
		SpeechGuard: 120 * time.Millisecond,
		MaxSegment:  3 * time.Second,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Fan.Detected {
		t.Fatalf("fan not detected: %+v suggestions=%+v", report.Fan, report.Suggestions)
	}
	if math.Abs(report.Fan.FundamentalHz-160) > 12 {
		t.Fatalf("fan fundamental %.1f Hz, want about 160 Hz", report.Fan.FundamentalHz)
	}
	if report.Fan.RPMPeriodS < 3.2 || report.Fan.RPMPeriodS > 4.8 {
		t.Fatalf("RPM modulation period %.3f s, want about 4 s (confidence %.2f)",
			report.Fan.RPMPeriodS, report.Fan.RPMPeriodConf)
	}
	if len(report.Sentences) != 3 {
		t.Fatalf("sentences=%d, want 3: %+v", len(report.Sentences), report.Sentences)
	}
	want := [][2]float64{{1, 2.5}, {4.2, 5.4}, {7, 8.6}}
	for i, sentence := range report.Sentences {
		if math.Abs(sentence.StartS-want[i][0]) > 0.20 || math.Abs(sentence.EndS-want[i][1]) > 0.32 {
			t.Fatalf("sentence %d = %.3f..%.3f, want %.3f..%.3f",
				i, sentence.StartS, sentence.EndS, want[i][0], want[i][1])
		}
	}
	notches, guarded := 0, 0
	for _, rec := range report.Suggestions {
		if rec.Action == "notch_fan_harmonics" || rec.Action == "adaptive_harmonic_notch" {
			notches++
		}
		if rec.PreserveEdges && rec.SpeechOverlapRatio > 0 {
			guarded++
		}
	}
	if notches == 0 || guarded == 0 {
		t.Fatalf("notches=%d guarded=%d suggestions=%+v", notches, guarded, report.Suggestions)
	}
	assertContiguous(t, report)
	t.Logf("fan=%.1fHz period=%.2fs events=%d sentences=%d suggestions=%d notches=%d guarded=%d",
		report.Fan.FundamentalHz, report.Fan.RPMPeriodS, len(report.FanEvents),
		len(report.Sentences), len(report.Suggestions), notches, guarded)
}

func TestAnalyzePreservesNonHarmonicAmbience(t *testing.T) {
	const sampleRate = 16000
	rng := rand.New(rand.NewSource(11))
	samples := make([]float64, 6*sampleRate)
	for i := range samples {
		t := float64(i) / sampleRate
		gain := 0.7 + 0.25*math.Sin(2*math.Pi*t/2.5)
		samples[i] = gain * 0.012 * rng.NormFloat64()
	}
	report, err := Analyze(samples, sampleRate, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if report.Fan.Detected {
		t.Fatalf("broadband ambience mistaken for fan: %+v", report.Fan)
	}
	if len(report.Suggestions) == 0 {
		t.Fatal("no suggestions")
	}
	for _, rec := range report.Suggestions {
		if rec.Action != "preserve_ambience" {
			t.Fatalf("ambience action = %q, want preserve_ambience", rec.Action)
		}
	}
	assertContiguous(t, report)
}

func TestStationaryFanIsNotReportedAsCyclic(t *testing.T) {
	const sampleRate = 16000
	rng := rand.New(rand.NewSource(19))
	samples := make([]float64, 6*sampleRate)
	for i := range samples {
		t := float64(i) / sampleRate
		for k := 1; k <= 9; k++ {
			samples[i] += 0.008 / math.Sqrt(float64(k)) * math.Sin(2*math.Pi*190*float64(k)*t)
		}
		samples[i] += 0.001 * rng.NormFloat64()
	}
	report, err := Analyze(samples, sampleRate, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !report.Fan.Detected || math.Abs(report.Fan.FundamentalHz-190) > 8 {
		t.Fatalf("stationary fan not identified: %+v", report.Fan)
	}
	if report.Fan.RPMPeriodS != 0 {
		t.Fatalf("stationary fan reported cycle %.3f s", report.Fan.RPMPeriodS)
	}
}

func syntheticInterview(sampleRate int, duration float64) []float64 {
	n := int(duration * float64(sampleRate))
	out := make([]float64, n)
	rng := rand.New(rand.NewSource(7))
	voice := [][2]float64{{1.0, 2.5}, {4.2, 5.4}, {7.0, 8.6}}
	var fanPhase, voicePhase float64
	for i := 0; i < n; i++ {
		t := float64(i) / float64(sampleRate)
		fanF0 := 160 + 9*math.Sin(2*math.Pi*t/4.0)
		fan := 0.0
		for k := 1; k <= 8; k++ {
			fan += 0.010 / math.Sqrt(float64(k)) * math.Sin(float64(k)*fanPhase)
		}
		fanPhase += 2 * math.Pi * fanF0 / float64(sampleRate)

		speech := 0.0
		if envelope := speechEnvelope(t, voice); envelope > 0 {
			pitch := 118 + 12*math.Sin(2*math.Pi*2.1*t)
			voicePhase += 2 * math.Pi * pitch / float64(sampleRate)
			for k := 1; k <= 24; k++ {
				hz := float64(k) * pitch
				if hz > 7000 {
					break
				}
				formant := formantWeight(hz)
				speech += envelope * 0.025 * formant * math.Sin(float64(k)*voicePhase)
			}
		}
		ambient := 0.0012 * rng.NormFloat64()
		agc := 0.72 + 0.22*math.Sin(2*math.Pi*t/6.0)
		out[i] = agc * (fan + speech + ambient)
	}
	return out
}

func speechEnvelope(t float64, spans [][2]float64) float64 {
	for _, span := range spans {
		if t < span[0] || t >= span[1] {
			continue
		}
		attack := math.Min(1, (t-span[0])/0.035)
		release := math.Min(1, (span[1]-t)/0.05)
		return math.Min(attack, release)
	}
	return 0
}

func formantWeight(hz float64) float64 {
	var weight float64
	for _, f := range []float64{520, 1250, 2450} {
		weight += math.Exp(-math.Pow((hz-f)/260, 2))
	}
	return 0.15 + weight
}

func assertContiguous(t *testing.T, report Report) {
	t.Helper()
	if len(report.Suggestions) == 0 {
		t.Fatal("no suggestions")
	}
	if report.Suggestions[0].StartSample != 0 {
		t.Fatalf("first suggestion starts at %d", report.Suggestions[0].StartSample)
	}
	for i := 1; i < len(report.Suggestions); i++ {
		if report.Suggestions[i-1].EndSample != report.Suggestions[i].StartSample {
			t.Fatalf("gap or overlap at suggestion %d: %+v", i, report.Suggestions)
		}
	}
}
