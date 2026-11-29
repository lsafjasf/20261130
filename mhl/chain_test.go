package mhl

import "testing"

func TestBuildTransferChainIsIdempotentAndCasePreserving(t *testing.T) {
	size := int64(5)
	first := ManifestFile{
		Source: "one.mhl",
		Entries: []Entry{
			{
				RelativePath: "Clips/A.mov",
				Size:         &size,
				Hashes:       []Hash{{Algorithm: "sha256", Value: "aaa"}},
				Source:       "one.mhl",
			},
			{
				RelativePath: "clips/a.mov",
				Size:         &size,
				Hashes:       []Hash{{Algorithm: "sha256", Value: "bbb"}},
				Source:       "one.mhl",
			},
		},
	}
	retry := ManifestFile{
		Source: "two.mhl",
		Entries: []Entry{{
			RelativePath: "Clips/A.mov",
			Size:         &size,
			Hashes:       []Hash{{Algorithm: "sha256", Value: "aaa"}},
			Source:       "two.mhl",
		}},
	}

	links := BuildTransferChain([]ManifestFile{first, retry})
	if len(links) != 2 {
		t.Fatalf("links = %d, want 2: %#v", len(links), links)
	}
	if links[0].RelativePath != "Clips/A.mov" || links[1].RelativePath != "clips/a.mov" {
		t.Fatalf("case was folded: %#v", links)
	}
	if links[0].SHA256 != "aaa" || links[0].Digest != "aaa" || links[0].Occurrences != 2 {
		t.Fatalf("unexpected aggregate: %#v", links[0])
	}
	if len(links[0].Sources) != 2 || links[0].Sources[0] != "one.mhl" || links[0].Sources[1] != "two.mhl" {
		t.Fatalf("sources = %#v", links[0].Sources)
	}
}
