package dk

import "testing"

func TestRawDetectsHalfFrameAndEarlyRelease(t *testing.T) {
	in := Report{Interlaced: true, Frames: []Frame{
		{FrameNo: 0, StartPTS: 0, Fields: []Field{
			{FrameNo: 0, FieldNo: 0, Parity: "T", FillPTS: 0, KeyPTS: 1},
			{FrameNo: 0, FieldNo: 1, Parity: "B", FillPTS: 1, KeyPTS: 1},
		}},
		{FrameNo: 1, StartPTS: 2, Fields: []Field{
			visibleField(1, 2, "T", 2, true),
			visibleField(1, 3, "B", 3, false),
		}},
	}}
	got := AnalyzeWithOptions(in, DefaultOptions(Raw))

	if got.HalfFrames != 1 {
		t.Fatalf("half frames = %d, want 1", got.HalfFrames)
	}
	if got.EarlyReleases != 1 {
		t.Fatalf("early releases = %d, want 1", got.EarlyReleases)
	}
	if !hasFlag(got.Frames[0].Fields[0].Flags, FlagHalfFrame) {
		t.Fatal("first field should identify HALF_FRAME")
	}
	if !hasFlag(got.Frames[1].Fields[1].Flags, FlagEarlyRelease) {
		t.Fatal("B field should identify EARLY_RELEASE")
	}
	if got.Frames[1].Verdict != "FAIL" {
		t.Fatalf("frame 1 verdict = %q, want FAIL", got.Frames[1].Verdict)
	}
}

func TestAlignedRetimesAndHoldsLastKey(t *testing.T) {
	in := Report{Interlaced: true, Frames: []Frame{
		{FrameNo: 0, StartPTS: 0, Fields: []Field{
			{FrameNo: 0, FieldNo: 0, Parity: "T", FillPTS: 0, KeyPTS: 1},
			{FrameNo: 0, FieldNo: 1, Parity: "B", FillPTS: 1, KeyPTS: 1},
		}},
		{FrameNo: 1, StartPTS: 2, Fields: []Field{
			visibleField(1, 2, "T", 2, true),
			visibleField(1, 3, "B", 3, false),
		}},
		{FrameNo: 2, StartPTS: 4, Fields: []Field{
			visibleField(2, 4, "T", 4, false),
			visibleField(2, 5, "B", 5, false),
		}},
		{FrameNo: 3, StartPTS: 6, Fields: []Field{
			{FrameNo: 3, FieldNo: 6, Parity: "T", FillPTS: 6, KeyPTS: 6},
			{FrameNo: 3, FieldNo: 7, Parity: "B", FillPTS: 7, KeyPTS: 7},
		}},
	}}
	got := Analyze(in)

	if got.MissingKeys != 1 {
		t.Fatalf("missing keys = %d, want 1", got.MissingKeys)
	}
	if got.HeldFields != 3 {
		t.Fatalf("held fields = %d, want 3", got.HeldFields)
	}
	if got.EarlyReleases != 0 || got.HalfFrames != 0 {
		t.Fatalf("aligned summary should hide repaired defects: %+v", got)
	}
	if got.Frames[0].Fields[0].KeyPTS != 0 {
		t.Fatalf("retimed key PTS = %d, want 0", got.Frames[0].Fields[0].KeyPTS)
	}
	for _, fld := range got.Frames[1].Fields[1:] {
		if !fld.Held || fld.KeyPTS != 2 {
			t.Fatalf("field %d: held=%v keyPTS=%d, want true/2", fld.FieldNo, fld.Held, fld.KeyPTS)
		}
	}
	if got.Frames[3].Fields[0].Held {
		t.Fatal("key should release when fill disappears")
	}
}

func TestEdgeFlickerFindsMiddleOutlier(t *testing.T) {
	in := Report{Interlaced: true, Frames: []Frame{
		{FrameNo: 0, StartPTS: 0, Fields: []Field{
			visibleWithEdges(0, 0, "T", 0, 100),
			visibleWithEdges(0, 1, "B", 1, 300),
			visibleWithEdges(1, 2, "T", 2, 100),
		}},
	}}
	got := Analyze(in)
	if !got.Frames[0].Fields[1].EdgeFlicker {
		t.Fatal("isolated edge spike should be flagged")
	}
	if got.EdgeFlickers != 1 {
		t.Fatalf("edge flickers = %d, want 1", got.EdgeFlickers)
	}
}

func visibleField(frame, field int, parity string, pts int, hasKey bool) Field {
	f := Field{
		FrameNo: frame, FieldNo: field, Parity: parity,
		FillPTS: pts, KeyPTS: pts, HasFillFG: true,
		FillFGBBox:    Box{Min: Point{X: 10, Y: 20}, Max: Point{X: 80, Y: 60}},
		AlphaCoverage: 0.02, EdgePixels: 200,
	}
	if hasKey {
		f.HasKey = true
		f.KeyBBox = f.FillFGBBox
	}
	return f
}

func visibleWithEdges(frame, field int, parity string, pts, edges int) Field {
	f := visibleField(frame, field, parity, pts, true)
	f.EdgePixels = edges
	return f
}
