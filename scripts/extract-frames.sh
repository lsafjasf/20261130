#!/usr/bin/env bash
#
# extract-frames.sh - collect matched proxy/original still frames and ffprobe
# sidecars for safeframeaudit.
#
# Frames are extracted at the SAME source timecodes on both sides so the audit
# can prove an overlay exists on the proxy but not on the camera original.
# Timecodes are passed explicitly; never rely on "the first frame looks right".
#
# Usage:
#   extract-frames.sh OUT_DIR TIMECODE [TIMECODE...] -- PROXY ORIGINAL
#
# Example:
#   extract-frames.sh work/A001C002 00:00:01 00:00:05 00:00:09 \
#       -- /cards/proxy/A001C002_proxy.mov /cards/original/A001C002.mov
set -euo pipefail

if [[ $# -lt 4 ]]; then
	echo "usage: $0 OUT_DIR TIMECODE [TIMECODE...] -- PROXY ORIGINAL" >&2
	exit 2
fi

out_dir=$1
shift

timecodes=()
while [[ $# -gt 0 && "$1" != "--" ]]; do
	timecodes+=("$1")
	shift
done
[[ "${1:-}" == "--" ]] && shift
proxy=$1
original=$2

if [[ ${#timecodes[@]} -lt 3 ]]; then
	echo "at least three timecodes (head/middle/tail) are required" >&2
	exit 2
fi

mkdir -p "$out_dir/frames" "$out_dir/probes"
proxy_base=$(basename "$proxy")
original_base=$(basename "$original")

ffprobe -v error -show_format -show_streams -of json "$proxy" \
	> "$out_dir/probes/${proxy_base}.probe.json"
ffprobe -v error -show_format -show_streams -of json "$original" \
	> "$out_dir/probes/${original_base}.probe.json"

index=1
for timecode in "${timecodes[@]}"; do
	# PNG keeps the comparison lossless; the audit decodes to RGB itself.
	ffmpeg -hide_banner -loglevel error -ss "$timecode" -i "$proxy" \
		-frames:v 1 -pix_fmt rgb24 \
		"$out_dir/frames/proxy_f${index}.png"
	ffmpeg -hide_banner -loglevel error -ss "$timecode" -i "$original" \
		-frames:v 1 -pix_fmt rgb24 \
		"$out_dir/frames/original_f${index}.png"
	index=$((index + 1))
done

echo "wrote $((index - 1)) matched frame pairs and 2 probe sidecars under $out_dir"
