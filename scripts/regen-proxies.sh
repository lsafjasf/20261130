#!/usr/bin/env bash
#
# regen-proxies.sh - rebuild proxies from camera originals after a bake.
#
# The old proxies contain monitor safety frames/center marks in their pixels,
# so they cannot be cleaned in place. The only reliable path is a fresh
# transcode from the original, with every overlay/burn-in path disabled.
#
# Usage:
#   regen-proxies.sh OUT_DIR PROXY_WIDTH ORIGINAL [ORIGINAL...]
#
# Example:
#   regen-proxies.sh /vol/proxies_rebuilt 1920 /vol/originals/A001*.mov
set -euo pipefail

if [[ $# -lt 3 ]]; then
	echo "usage: $0 OUT_DIR PROXY_WIDTH ORIGINAL [ORIGINAL...]" >&2
	exit 2
fi

out_dir=$1
proxy_width=$2
shift 2
mkdir -p "$out_dir"

if ! [[ "$proxy_width" =~ ^[0-9]+$ ]]; then
	echo "PROXY_WIDTH must be a pixel width, got: $proxy_width" >&2
	exit 2
fi

for original in "$@"; do
	if [[ ! -f "$original" ]]; then
		echo "missing original: $original" >&2
		exit 1
	fi
	base=$(basename "$original")
	output="$out_dir/${base%.*}_proxy.mov"

	# Scale only (no crop, no overlay, no drawtext, no LUT burn-in). ProRes 422
	# LT keeps editing-friendly intra-frame compression without another 4:2:0
	# generation; switch to h264/yuv420p only if the offline workflow demands it.
	ffmpeg -hide_banner -nostdin -i "$original" \
		-map 0:v:0 -map 0:a? \
		-vf "scale=${proxy_width}:-2:flags=lanczos" \
		-c:v prores_ks -profile:v 1 -pix_fmt yuv422p10le \
		-c:a pcm_s16le \
		-movflags +faststart \
		"$output"

	echo "rebuilt $output"
done

cat <<'NOTE'

Next steps before accepting the rebuilt proxies:
  1. Re-run extract-frames.sh at head/middle/tail timecodes for every clip.
  2. Re-run safeframeaudit; every clip must read no_overlay.
  3. Keep the old baked proxies read-only under PROXIES_BAKED_DO_NOT_CONFORM/.
  4. Re-link the edit timeline by reel/timecode, never by visual similarity.
NOTE
