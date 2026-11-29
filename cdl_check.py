#!/usr/bin/env python3
"""ASC CDL sidecar checker.

Parses Slope/Offset/Power/Saturation from an ASC CDL sidecar file,
applies the grade in both pipeline orders (matrix-before-transfer and
transfer-before-matrix), reports the divergence, and verifies that the
original camera media was not baked (checksum-stable, opened read-only).

Missing CDL parameters are a hard error: the tool exits with code 2
and prints a BLOCKED verdict.
"""

import argparse
import hashlib
import json
import math
import os
import sys
import xml.etree.ElementTree as ET

EXIT_OK = 0
EXIT_DIVERGED = 1
EXIT_BLOCKED = 2

REQUIRED_PARAMS = ("Slope", "Offset", "Power", "Saturation")

# Rec.709 luma weights, per ASC CDL spec saturation model.
LUMA_709 = (0.2126, 0.7152, 0.0722)


class CdlError(Exception):
    """Fatal CDL problem; always blocks the run."""


def _localname(tag):
    return tag.rsplit("}", 1)[-1]


def _parse_triplet(text, name):
    parts = text.replace(",", " ").split()
    if len(parts) != 3:
        raise CdlError(
            "BLOCKED: %s must have exactly 3 components, got %d (%r)"
            % (name, len(parts), text)
        )
    try:
        return tuple(float(p) for p in parts)
    except ValueError as exc:
        raise CdlError("BLOCKED: %s is not numeric: %r" % (name, text)) from exc


def parse_cdl_xml(path):
    """Extract SOP+SAT from a .cdl/.ccc XML sidecar."""
    try:
        tree = ET.parse(path)
    except ET.ParseError as exc:
        raise CdlError("BLOCKED: sidecar %s is not well-formed XML: %s" % (path, exc))
    found = {}
    for elem in tree.iter():
        name = _localname(elem.tag)
        if name in ("Slope", "Offset", "Power") and name not in found:
            if elem.text is None or not elem.text.strip():
                raise CdlError("BLOCKED: <%s> present but empty in %s" % (name, path))
            found[name] = _parse_triplet(elem.text.strip(), name)
        elif name == "Saturation" and name not in found:
            if elem.text is None or not elem.text.strip():
                raise CdlError("BLOCKED: <Saturation> present but empty in %s" % path)
            try:
                found[name] = float(elem.text.strip())
            except ValueError as exc:
                raise CdlError(
                    "BLOCKED: Saturation is not numeric: %r" % elem.text
                ) from exc
    return found


def parse_cdl_json(path):
    """Extract SOP+SAT from a JSON sidecar (keys case-insensitive)."""
    try:
        with open(path, "r", encoding="utf-8") as fh:
            data = json.load(fh)
    except (OSError, json.JSONDecodeError) as exc:
        raise CdlError("BLOCKED: cannot read JSON sidecar %s: %s" % (path, exc))
    lowered = {str(k).lower(): v for k, v in data.items()}
    found = {}
    for key in ("slope", "offset", "power"):
        if key in lowered:
            val = lowered[key]
            if isinstance(val, str):
                found[key.capitalize()] = _parse_triplet(val, key.capitalize())
            elif isinstance(val, (list, tuple)) and len(val) == 3:
                found[key.capitalize()] = tuple(float(x) for x in val)
            else:
                raise CdlError("BLOCKED: %s must be 3 numbers, got %r" % (key, val))
    if "saturation" in lowered:
        found["Saturation"] = float(lowered["saturation"])
    return found


def parse_sidecar(path):
    ext = os.path.splitext(path)[1].lower()
    if ext == ".json":
        found = parse_cdl_json(path)
    else:
        found = parse_cdl_xml(path)
    missing = [p for p in REQUIRED_PARAMS if p not in found]
    if missing:
        raise CdlError(
            "BLOCKED: sidecar %s is missing required CDL parameter(s): %s"
            % (path, ", ".join(missing))
        )
    return found


def clamp01(x):
    return 0.0 if x < 0.0 else (1.0 if x > 1.0 else x)


def apply_sop(rgb, slope, offset, power):
    """ASC CDL slope/offset/power per channel: ((i*s)+o)^p, clamped."""
    out = []
    for c in range(3):
        v = rgb[c] * slope[c] + offset[c]
        v = clamp01(v)
        out.append(clamp01(v ** power[c]))
    return out


def apply_saturation(rgb, sat, luma=LUMA_709):
    """ASC CDL saturation: lerp between luma and the graded color."""
    y = rgb[0] * luma[0] + rgb[1] * luma[1] + rgb[2] * luma[2]
    return [clamp01(y + (rgb[c] - y) * sat) for c in range(3)]


def apply_cdl(rgb, cdl):
    graded = apply_sop(rgb, cdl["Slope"], cdl["Offset"], cdl["Power"])
    return apply_saturation(graded, cdl["Saturation"])


def transfer_encode(v, kind="gamma24"):
    """Scene-linear -> display-referred transfer (OETF-ish)."""
    v = clamp01(v)
    if kind == "gamma24":
        return v ** (1.0 / 2.4)
    if kind == "rec709":
        if v < 0.018:
            return 4.5 * v
        return 1.099 * (v ** 0.45) - 0.099
    raise CdlError("BLOCKED: unknown transfer function %r" % kind)


def pipeline_proxy_order(rgb, cdl, transfer="gamma24"):
    """Proxy order: CDL matrix in scene-linear, transfer function AFTER."""
    graded = apply_cdl(rgb, cdl)
    return [transfer_encode(v, transfer) for v in graded]


def pipeline_original_order(rgb, cdl, transfer="gamma24"):
    """Original order: transfer function FIRST, CDL matrix in display space."""
    encoded = [transfer_encode(v, transfer) for v in rgb]
    return apply_cdl(encoded, cdl)


def compare_orders(samples, cdl, transfer="gamma24"):
    """Run both orders over RGB samples; return divergence statistics."""
    max_delta = 0.0
    sum_sq = 0.0
    count = 0
    worst = None
    for rgb in samples:
        a = pipeline_proxy_order(rgb, cdl, transfer)
        b = pipeline_original_order(rgb, cdl, transfer)
        for c in range(3):
            d = abs(a[c] - b[c])
            sum_sq += d * d
            count += 1
            if d > max_delta:
                max_delta = d
                worst = (rgb, a, b)
    rmse = math.sqrt(sum_sq / count) if count else 0.0
    return {"max_delta": max_delta, "rmse": rmse, "worst": worst}


def sha256_file(path):
    digest = hashlib.sha256()
    with open(path, "rb") as fh:  # read-only: originals are never written
        for chunk in iter(lambda: fh.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


def verify_not_baked(media_paths):
    """Hash originals before and after the analysis to prove no baking."""
    before = {}
    for path in media_paths:
        if not os.path.isfile(path):
            raise CdlError("BLOCKED: original media not found: %s" % path)
        before[path] = (sha256_file(path), os.stat(path).st_mtime_ns)
    return before


def confirm_not_baked(before):
    """Re-hash after analysis; any change means the pipeline baked media."""
    problems = []
    for path, (digest, mtime) in before.items():
        now = sha256_file(path)
        if now != digest:
            problems.append("%s: sha256 changed (%s -> %s)" % (path, digest, now))
        elif os.stat(path).st_mtime_ns != mtime:
            problems.append("%s: mtime changed" % path)
    return problems


def synthetic_samples(steps=16):
    """Deterministic RGB ramp covering the unit cube (no media needed)."""
    out = []
    for ri in range(steps):
        for gi in range(steps):
            for bi in range(steps):
                out.append(
                    (ri / (steps - 1), gi / (steps - 1), bi / (steps - 1))
                )
    return out


def frame_samples(media_path, frame="0", max_pixels=4096):
    """Pull one frame from media via ffmpeg as linear-ish RGB float samples."""
    import subprocess

    cmd = [
        "ffmpeg", "-v", "error",
        "-i", media_path,
        "-vf", "select=eq(n\\,%s)" % frame,
        "-frames:v", "1",
        "-f", "rawvideo", "-pix_fmt", "rgb48", "-",
    ]
    probe = subprocess.run(
        ["ffprobe", "-v", "error", "-select_streams", "v:0",
         "-show_entries", "stream=width,height", "-of", "csv=p=0", media_path],
        capture_output=True, text=True, check=True,
    )
    width, height = (int(x) for x in probe.stdout.strip().split(","))
    raw = subprocess.run(cmd, capture_output=True, check=True).stdout
    total = width * height
    stride = max(1, total // max_pixels)
    samples = []
    for px in range(0, total, stride):
        base = px * 6
        if base + 6 > len(raw):
            break
        r = int.from_bytes(raw[base:base + 2], "little") / 65535.0
        g = int.from_bytes(raw[base + 2:base + 4], "little") / 65535.0
        b = int.from_bytes(raw[base + 4:base + 6], "little") / 65535.0
        samples.append((r, g, b))
    return samples


def main(argv=None):
    ap = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    ap.add_argument("--sidecar", required=True, help=".cdl/.ccc XML or .json sidecar")
    ap.add_argument("--original", action="append", default=[],
                    help="original camera media (repeatable); hashed before/after")
    ap.add_argument("--proxy", action="append", default=[],
                    help="proxy media (repeatable); hashed before/after")
    ap.add_argument("--transfer", default="gamma24",
                    choices=("gamma24", "rec709"),
                    help="display transfer function used in the pipelines")
    ap.add_argument("--tolerance", type=float, default=1e-3,
                    help="max allowed per-channel delta between the two orders")
    ap.add_argument("--from-media", action="store_true",
                    help="sample pixels from the first original via ffmpeg "
                         "instead of the synthetic ramp")
    args = ap.parse_args(argv)

    try:
        cdl = parse_sidecar(args.sidecar)
    except CdlError as exc:
        print(str(exc), file=sys.stderr)
        return EXIT_BLOCKED

    print("CDL parameters from %s:" % args.sidecar)
    print("  Slope      = %.6f %.6f %.6f" % cdl["Slope"])
    print("  Offset     = %.6f %.6f %.6f" % cdl["Offset"])
    print("  Power      = %.6f %.6f %.6f" % cdl["Power"])
    print("  Saturation = %.6f" % cdl["Saturation"])

    media = args.original + args.proxy
    try:
        baseline = verify_not_baked(media)
        if args.from_media and args.original:
            samples = frame_samples(args.original[0])
        else:
            samples = synthetic_samples()
        stats = compare_orders(samples, cdl, args.transfer)
        problems = confirm_not_baked(baseline)
    except CdlError as exc:
        print(str(exc), file=sys.stderr)
        return EXIT_BLOCKED

    print("Order comparison (%s, %d samples):" % (args.transfer, len(samples)))
    print("  proxy order    : linear -> CDL matrix -> transfer")
    print("  original order : linear -> transfer -> CDL matrix")
    print("  max |delta|    = %.6f" % stats["max_delta"])
    print("  RMSE           = %.6f" % stats["rmse"])
    if stats["worst"]:
        rgb, a, b = stats["worst"]
        print("  worst sample   : in=%s proxy=%s original=%s"
              % (tuple(round(v, 4) for v in rgb),
                 tuple(round(v, 4) for v in a),
                 tuple(round(v, 4) for v in b)))

    if problems:
        for p in problems:
            print("BLOCKED: original media modified: %s" % p, file=sys.stderr)
        return EXIT_BLOCKED
    print("Integrity: %d media file(s) unchanged (sha256 verified); "
          "originals not baked." % len(media))

    if stats["max_delta"] > args.tolerance:
        print("DIVERGED: application orders differ beyond tolerance %.6f"
              % args.tolerance)
        return EXIT_DIVERGED
    print("OK: both orders agree within tolerance %.6f" % args.tolerance)
    return EXIT_OK


if __name__ == "__main__":
    sys.exit(main())
