package conform

import (
	"strings"
	"testing"
)

func testHash(char string) string {
	return strings.Repeat(char, 64)
}

func TestNormalizeVersion(t *testing.T) {
	tests := map[string]string{
		"v1":          "v001",
		"V001":        "v001",
		"1":           "v001",
		"version_12":  "v012",
		"ver-7b":      "v007b",
		"  v0042  ":   "v042",
		"delivery_02": "delivery_02",
	}
	for input, want := range tests {
		got, err := NormalizeVersion(input)
		if err != nil {
			t.Errorf("NormalizeVersion(%q): %v", input, err)
			continue
		}
		if got != want {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestIdentityRequiresAllFourLayers(t *testing.T) {
	base, err := NewIdentity("SH010", testHash("a"), 1001, 1050, "v1")
	if err != nil {
		t.Fatal(err)
	}
	variants := []Identity{
		base,
		func() Identity { value := base; value.ShotName = "SH011"; return value }(),
		func() Identity { value := base; value.SourceSHA256 = testHash("b"); return value }(),
		func() Identity { value := base; value.StartFrame = 1002; return value }(),
		func() Identity { value := base; value.EndFrame = 1051; return value }(),
		func() Identity { value := base; value.Version = "v002"; return value }(),
	}
	seen := make(map[string]struct{})
	for _, identity := range variants {
		key := identity.Key()
		if _, exists := seen[key]; exists {
			t.Fatalf("identity key collision: %s", key)
		}
		seen[key] = struct{}{}
	}

	normalized, err := NewIdentity("SH010", testHash("a"), 1001, 1050, "V001")
	if err != nil {
		t.Fatal(err)
	}
	if normalized.Key() != base.Key() {
		t.Fatal("normalized versions should produce the same identity")
	}
}

func TestIdentityRejectsInvalidRangeAndHash(t *testing.T) {
	if _, err := NewIdentity("SH010", testHash("a"), 10, 9, "v1"); err == nil {
		t.Fatal("expected reversed frame range to fail")
	}
	if _, err := NewIdentity("SH010", "not-a-hash", 1, 2, "v1"); err == nil {
		t.Fatal("expected invalid hash to fail")
	}
	if _, err := NewIdentity("", testHash("a"), 1, 2, "v1"); err == nil {
		t.Fatal("expected empty shot name to fail")
	}
}
