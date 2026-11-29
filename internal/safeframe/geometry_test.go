package safeframe

import "testing"

func TestDetectGeometrySafetyFrameAndCenter(t *testing.T) {
	const w, h = 160, 90
	mask := make([]bool, w*h)
	set := func(x, y int) { mask[y*w+x] = true }
	const insetX, insetY = 14, 10
	for x := insetX; x < w-insetX; x++ {
		set(x, insetY)
		set(x, h-insetY)
	}
	for y := insetY; y < h-insetY; y++ {
		set(insetX, y)
		set(w-insetX, y)
	}
	cx, cy := w/2, h/2
	for x := cx - 6; x <= cx+6; x++ {
		set(x, cy)
	}
	for y := cy - 6; y <= cy+6; y++ {
		set(cx, y)
	}

	geometry := detectGeometry(mask, w, h, DefaultConfig())
	if !geometry.SafetyFrame {
		t.Fatal("expected symmetric inset rectangle to be recognized")
	}
	if !geometry.CenterMark {
		t.Fatal("expected centered cross ticks to be recognized")
	}
	if len(geometry.HorizontalLines) < 2 || len(geometry.VerticalLines) < 2 {
		t.Fatalf("expected at least two lines per axis, got h=%d v=%d",
			len(geometry.HorizontalLines), len(geometry.VerticalLines))
	}
}

func TestDetectGeometryIgnoresAsymmetricRealLine(t *testing.T) {
	const w, h = 160, 90
	mask := make([]bool, w*h)
	// A bright off-center architectural edge, like a real door frame.
	for y := 12; y < 78; y++ {
		mask[y*w+108] = true
	}
	for x := 108; x < 126; x++ {
		mask[12*w+x] = true
	}

	geometry := detectGeometry(mask, w, h, DefaultConfig())
	if geometry.SafetyFrame {
		t.Fatal("asymmetric real-world line must not form a safety frame")
	}
	if geometry.CenterMark {
		t.Fatal("off-center line must not form a center mark")
	}
}

func TestDetectGeometryRejectsShortNoise(t *testing.T) {
	const w, h = 160, 90
	mask := make([]bool, w*h)
	for i := 0; i < 40; i++ {
		mask[(i*7)%(w*h)] = true
	}
	geometry := detectGeometry(mask, w, h, DefaultConfig())
	if geometry.SafetyFrame || geometry.CenterMark {
		t.Fatal("scattered color noise must not produce overlay geometry")
	}
}

func TestColorMaskTolerance(t *testing.T) {
	frame := raster{
		width:  3,
		height: 1,
		rgb: []uint8{
			255, 255, 255,
			240, 240, 240,
			200, 30, 30,
		},
	}
	spec := ColorSpec{RGB: RGB{R: 255, G: 255, B: 255}, Tolerance: 26}
	mask := colorMask(frame, spec)
	if !mask[0] || !mask[1] {
		t.Fatal("near-white pixels must match within tolerance")
	}
	if mask[2] {
		t.Fatal("saturated red pixel must not match white overlay")
	}
}

func TestMaskOverlap(t *testing.T) {
	proxy := []bool{true, true, true, false}
	original := []bool{true, false, true, false}
	if got := maskOverlap(proxy, original); got != 2.0/3.0 {
		t.Fatalf("overlap = %v, want %v", got, 2.0/3.0)
	}
}

func TestResizeMaskNearest(t *testing.T) {
	src := []bool{true, false, false, true}
	out := resizeMaskNearest(src, 2, 2, 4, 4)
	want := []bool{
		true, true, false, false,
		true, true, false, false,
		false, false, true, true,
		false, false, true, true,
	}
	if len(out) != 16 {
		t.Fatalf("nearest-neighbor resize produced wrong mapping: %v", out)
	}
	for i := range want {
		if out[i] != want[i] {
			t.Fatalf("resize at %d = %v, want %v (full: %v)", i, out[i], want[i], out)
		}
	}
}
