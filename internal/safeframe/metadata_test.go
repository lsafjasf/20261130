package safeframe

import (
	"os"
	"path/filepath"
	"testing"
)

const proxyProbeJSON = `{
  "streams": [
    {
      "codec_type": "video",
      "codec_name": "h264",
      "pix_fmt": "yuv420p",
      "width": 1920,
      "height": 1080,
      "color_primaries": "bt709",
      "color_transfer": "bt709",
      "color_space": "bt709"
    }
  ]
}`

const originalProbeJSON = `{
  "streams": [
    {
      "codec_type": "video",
      "codec_name": "prores",
      "pix_fmt": "yuv422p10le",
      "width": 3840,
      "height": 2160,
      "color_primaries": "bt2020",
      "color_transfer": "smpte2084",
      "color_space": "bt2020nc"
    }
  ]
}`

func TestCompareMetadataFlagsDerivedEncode(t *testing.T) {
	dir := t.TempDir()
	proxyPath := filepath.Join(dir, "proxy.json")
	originalPath := filepath.Join(dir, "original.json")
	if err := os.WriteFile(proxyPath, []byte(proxyProbeJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(originalPath, []byte(originalProbeJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	clip := Clip{
		ID: "m1",
		Proxy: MediaRef{
			File: "m1_proxy.mov", ProbeJSON: proxyPath,
			FrameSamples: []string{"p.png"},
		},
		Original: &MediaRef{
			File: "m1_original.mov", ProbeJSON: originalPath,
			FrameSamples: []string{"o.png"},
		},
	}

	evidence := compareMetadata(dir, clip)
	if evidence.ProxyCodec != "h264" || evidence.OriginalCodec != "prores" {
		t.Fatalf("codecs not parsed: %+v", evidence)
	}
	var sawDerived, sawDimensions bool
	for _, signal := range evidence.Signals {
		if signal == ReasonProxyMetadataDerived {
			sawDerived = true
		}
		if signal == ReasonDimensionsDiffer {
			sawDimensions = true
		}
	}
	if !sawDerived {
		t.Fatalf("expected derived-encode signal, got %v", evidence.Signals)
	}
	if !sawDimensions {
		t.Fatalf("expected dimension-difference signal, got %v", evidence.Signals)
	}
}

func TestCompareMetadataMissingSidecarIsNonFatal(t *testing.T) {
	clip := Clip{
		ID:    "m2",
		Proxy: MediaRef{FrameSamples: []string{"p.png"}},
	}
	evidence := compareMetadata(t.TempDir(), clip)
	if evidence.Error == "" {
		t.Fatal("missing proxy sidecar must be reported, not fatal")
	}
}
