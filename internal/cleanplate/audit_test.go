package cleanplate

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func ptr(v int) *int {
	return &v
}

func writeFrame(t *testing.T, dir, name string, seed int, burned, invert bool) string {
	t.Helper()
	const width, height = 160, 90
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			r := uint8((x*3 + y + seed*17) % 180)
			g := uint8((x + y*2 + seed*11) % 180)
			b := uint8((x*2 + y*3 + seed*7) % 180)
			if invert {
				r, g, b = 255-r, 255-g, 255-b
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	if burned {
		for y := 72; y < 81; y++ {
			for x := 35; x < 125; x++ {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
			}
		}
		for y := 5; y < 16; y++ {
			for x := 135; x < 154; x++ {
				img.SetRGBA(x, y, color.RGBA{R: 255, G: 40, B: 30, A: 255})
			}
		}
	}
	path := filepath.Join(dir, name+".png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func makePair(t *testing.T, dir, prefix string, burned, invert bool) FramePair {
	t.Helper()
	return FramePair{
		Head: writeFrame(t, dir, prefix+"_head", 3, burned, invert),
		Tail: writeFrame(t, dir, prefix+"_tail", 7, burned, invert),
	}
}

func textlessDelivery(name string, pair FramePair) Delivery {
	return Delivery{
		Name:       name,
		ShotID:     "SH010",
		Kind:       KindTextless,
		Provenance: ProvenanceCameraOriginal,
		HeadFrame:  ptr(1001),
		TailFrame:  ptr(1048),
		Frames:     pair,
	}
}

func burnedDelivery(pair FramePair) Delivery {
	return Delivery{
		Name:       "burn_v1",
		ShotID:     "SH010",
		Kind:       KindBurnedIn,
		Provenance: ProvenanceBurnedSource,
		HeadFrame:  ptr(1001),
		TailFrame:  ptr(1048),
		Frames:     pair,
		Overlays:   Overlays{Subtitles: true, Logo: true},
	}
}

func baseShot(deliveries ...Delivery) Shot {
	return Shot{
		ID:        "SH010",
		ConformID: "SH010",
		HeadFrame: ptr(1001),
		TailFrame: ptr(1048),
		OverlayRegions: []Region{
			{Name: "subtitle", X: 30, Y: 68, Width: 100, Height: 16},
			{Name: "logo", X: 130, Y: 3, Width: 28, Height: 16},
		},
		Deliveries: deliveries,
	}
}

func TestCleanPlatePassesAgainstBurnedReference(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	clean := textlessDelivery("clean_v2", makePair(t, dir, "clean", false, false))
	shot := baseShot(burned, clean)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	if report.Summary.Ready != 1 || report.Summary.MustRemake != 0 {
		t.Fatalf("unexpected summary: %+v", report.Summary)
	}
	if len(report.Shots[0].Accepted) != 1 || report.Shots[0].Accepted[0] != "clean_v2" {
		t.Fatalf("clean plate was not accepted: %+v", report.Shots[0])
	}
}

func TestBurnedOnlyShotMustBeRemade(t *testing.T) {
	dir := t.TempDir()
	shot := baseShot(burnedDelivery(makePair(t, dir, "burn", true, false)))

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("status = %s, want %s", result.Status, StatusRemake)
	}
	requireReason(t, result.Reasons, ReasonMissingTextless)
	requireReason(t, result.Reasons, ReasonOnlyBurnedSources)
	requireReason(t, result.Reasons, ReasonBurnedIn)
	if len(report.RemakeIDs) != 1 || report.RemakeIDs[0] != "SH010" {
		t.Fatalf("remake list = %v", report.RemakeIDs)
	}
}

func TestBlurOrEraseCannotMasqueradeAsTextless(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	retouched := textlessDelivery("clean_erased", makePair(t, dir, "clean", false, false))
	retouched.Operation = "erase"
	retouched.DerivedFrom = "burn_v1"
	shot := baseShot(burned, retouched)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("retouched plate was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonRetouchedSource)
}

func TestExactCopyOfBurnedPairIsRejected(t *testing.T) {
	dir := t.TempDir()
	burnedPair := makePair(t, dir, "burn", true, false)
	burned := burnedDelivery(burnedPair)
	fake := textlessDelivery("fake_clean", burnedPair)
	shot := baseShot(burned, fake)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("burned copy was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonDuplicateOfBurned)
}

func TestWrongFramePictureIsRejected(t *testing.T) {
	dir := t.TempDir()
	burned := burnedDelivery(makePair(t, dir, "burn", true, false))
	wrong := textlessDelivery("wrong_take", makePair(t, dir, "wrong", false, true))
	shot := baseShot(burned, wrong)

	report, err := Audit(Manifest{Shots: []Shot{shot}}, dir, DefaultConfig())
	if err != nil {
		t.Fatal(err)
	}
	result := report.Shots[0]
	if result.Status != StatusRemake {
		t.Fatalf("wrong picture was accepted: %+v", result)
	}
	requireReason(t, result.Reasons, ReasonHeadPictureMismatch)
	requireReason(t, result.Reasons, ReasonTailPictureMismatch)
}

func requireReason(t *testing.T, reasons []Reason, want Reason) {
	t.Helper()
	for _, reason := range reasons {
		if reason == want {
			return
		}
	}
	t.Fatalf("missing reason %q in %v", want, reasons)
}
