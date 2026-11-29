package safeframe

import (
	"encoding/json"
	"os"
	"strings"
)

// ffprobeOutput is the subset of `ffprobe -show_format -show_streams -of json`
// that the audit reads. Unknown fields are ignored by design.
type ffprobeOutput struct {
	Streams []ffprobeStream `json:"streams"`
	Format  ffprobeFormat   `json:"format"`
}

type ffprobeStream struct {
	CodecType      string `json:"codec_type"`
	CodecName      string `json:"codec_name"`
	PixFmt         string `json:"pix_fmt"`
	Width          int    `json:"width"`
	Height         int    `json:"height"`
	ColorPrimaries string `json:"color_primaries"`
	ColorTransfer  string `json:"color_transfer"`
	ColorSpace     string `json:"color_space"`
	ColorRange     string `json:"color_range"`
}

type ffprobeFormat struct {
	FormatName string            `json:"format_name"`
	Tags       map[string]string `json:"tags"`
}

type probeSummary struct {
	codec      string
	pixFmt     string
	colorLabel string
	width      int
	height     int
}

func loadProbeSummary(base, path string) (probeSummary, error) {
	file, err := os.Open(resolve(base, path))
	if err != nil {
		return probeSummary{}, err
	}
	defer file.Close()
	var output ffprobeOutput
	if err := json.NewDecoder(file).Decode(&output); err != nil {
		return probeSummary{}, err
	}
	for _, stream := range output.Streams {
		if stream.CodecType == "video" {
			return probeSummary{
				codec:      stream.CodecName,
				pixFmt:     stream.PixFmt,
				colorLabel: joinNonEmpty(stream.ColorPrimaries, stream.ColorTransfer, stream.ColorSpace, stream.ColorRange),
				width:      stream.Width,
				height:     stream.Height,
			}, nil
		}
	}
	return probeSummary{}, os.ErrNotExist
}

func joinNonEmpty(parts ...string) string {
	kept := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.TrimSpace(part) != "" && part != "unknown" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, "/")
}

// compareMetadata builds corroborating evidence. It never returns an error
// that blocks pixel analysis: missing sidecars are reported as unavailable.
func compareMetadata(base string, clip Clip) MetadataEvidence {
	evidence := MetadataEvidence{
		ProxyFile:    clip.Proxy.File,
		OriginalFile: fileOrEmpty(clip.Original),
	}
	proxy, proxyErr := loadProbeSummary(base, clip.Proxy.ProbeJSON)
	if proxyErr != nil {
		evidence.Error = "proxy " + ReasonNoMetadata.String()
		return evidence
	}
	evidence.ProxyCodec, evidence.ProxyPixFmt = proxy.codec, proxy.pixFmt
	evidence.ProxyColor, evidence.ProxyWidth, evidence.ProxyHeight =
		proxy.colorLabel, proxy.width, proxy.height

	if clip.Original == nil || clip.Original.ProbeJSON == "" {
		evidence.Signals = []Reason{ReasonNoMetadata}
		return evidence
	}
	original, err := loadProbeSummary(base, clip.Original.ProbeJSON)
	if err != nil {
		evidence.Signals = []Reason{ReasonNoMetadata}
		return evidence
	}
	evidence.OriginalCodec, evidence.OriginalPixFmt = original.codec, original.pixFmt
	evidence.OriginalColor = original.colorLabel
	evidence.OriginalWidth, evidence.OriginalHeight = original.width, original.height

	if isProxyCodec(proxy.codec) && !isProxyCodec(original.codec) {
		evidence.Signals = append(evidence.Signals, ReasonProxyMetadataDerived)
	}
	if isEightBitFourTwoZero(proxy.pixFmt) && !isEightBitFourTwoZero(original.pixFmt) {
		evidence.Signals = append(evidence.Signals, ReasonProxyMetadataDerived)
	}
	if looksRec709(proxy.colorLabel) && !looksRec709(original.colorLabel) {
		evidence.Signals = append(evidence.Signals, ReasonProxyMetadataDerived)
	}
	if proxy.width != original.width || proxy.height != original.height {
		evidence.Signals = append(evidence.Signals, ReasonDimensionsDiffer)
	}
	return evidence
}

func fileOrEmpty(ref *MediaRef) string {
	if ref == nil {
		return ""
	}
	return ref.File
}

func isProxyCodec(codec string) bool {
	switch strings.ToLower(codec) {
	case "h264", "hevc", "h265", "av1", "mpeg4":
		return true
	}
	return false
}

func isEightBitFourTwoZero(pixFmt string) bool {
	pixFmt = strings.ToLower(pixFmt)
	if strings.Contains(pixFmt, "10") || strings.Contains(pixFmt, "12") ||
		strings.Contains(pixFmt, "16") || strings.Contains(pixFmt, "422") ||
		strings.Contains(pixFmt, "444") {
		return false
	}
	return strings.Contains(pixFmt, "420")
}

func looksRec709(label string) bool {
	label = strings.ToLower(label)
	return strings.Contains(label, "bt709") || strings.Contains(label, "709")
}

func (r Reason) String() string {
	return string(r)
}
