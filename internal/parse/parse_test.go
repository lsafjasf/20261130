package parse

import "testing"

func TestNormalizeScene(t *testing.T) {
	cases := map[string]string{
		"3":     "3",
		"03":    "3",
		"2a":    "2A",
		" 12B ": "12B",
		"2 A":   "2A",
	}
	for in, want := range cases {
		got, err := NormalizeScene(in)
		if err != nil || got != want {
			t.Fatalf("NormalizeScene(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	if _, err := NormalizeScene(""); err == nil {
		t.Fatal("expected error on empty scene")
	}
}

func TestParseSoundFilename(t *testing.T) {
	cases := []struct {
		name  string
		scene string
		take  int
	}{
		{"SCN1_T01.wav", "1", 1},
		{"SCN2_T02_alt.wav", "2", 2},
		{"3A-T2_PU.wav", "3A", 2},
		{"SCENE12_Take4 ambient.wav", "12", 4},
		{"12T04.wav", "12", 4},
	}
	for _, c := range cases {
		scene, take, err := ParseSoundFilename(c.name)
		if err != nil || scene != c.scene || take != c.take {
			t.Fatalf("ParseSoundFilename(%q) = %q/%d, %v; want %q/%d",
				c.name, scene, take, err, c.scene, c.take)
		}
	}
	if _, _, err := ParseSoundFilename("wildtrack.wav"); err == nil {
		t.Fatal("expected error on unparseable filename")
	}
}

func TestIsPickupNote(t *testing.T) {
	for _, note := range []string{"pickup", "Pick Up shot", "PU line", "补拍结尾", "pickup 补拍"} {
		if !IsPickupNote(note) {
			t.Fatalf("expected pickup detection for %q", note)
		}
	}
	if IsPickupNote("regular take") {
		t.Fatal("regular note must not be classified as pickup")
	}
}
