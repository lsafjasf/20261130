#!/usr/bin/env python3
"""stemalign - verify multi-stem resynthesis against a reference mix and
surgically repair sample-level misalignments (off-by-one at cut points),
delay-compensation errors and gain drift, touching only affected regions.

Workflow:
  analyze : measure per-stem, per-region start offset / delay comp / gain,
            locate the first inconsistent sample.
  fix     : rewrite only the affected regions of the offending stems.
"""

import argparse
import json
import struct
import sys


# ---------------------------------------------------------------- WAV I/O --

class WavError(Exception):
    pass


def read_wav(path):
    """Return (channels, sample_rate, fmt) where channels is a list of
    per-channel float lists normalized to [-1, 1].

    fmt is a dict describing the source encoding so write_wav can
    reproduce it bit-exactly for untouched samples.
    """
    with open(path, "rb") as fh:
        blob = fh.read()
    if blob[0:4] != b"RIFF" or blob[8:12] != b"WAVE":
        raise WavError("%s: not a RIFF/WAVE file" % path)
    pos = 12
    fmt_tag = nch = sr = bits = None
    raw = None
    while pos + 8 <= len(blob):
        cid = blob[pos:pos + 4]
        size = struct.unpack_from("<I", blob, pos + 4)[0]
        body = blob[pos + 8:pos + 8 + size]
        if cid == b"fmt ":
            fmt_tag, nch, sr = struct.unpack_from("<HHI", body, 0)
            bits = struct.unpack_from("<H", body, 14)[0]
        elif cid == b"data":
            raw = body
        pos += 8 + size + (size & 1)
    if fmt_tag is None or raw is None:
        raise WavError("%s: missing fmt or data chunk" % path)
    if fmt_tag == 1:
        scale = float(1 << (bits - 1))
        if bits == 16:
            ints = struct.unpack("<%dh" % (len(raw) // 2), raw)
        elif bits == 24:
            ints = _unpack_s24(raw)
        elif bits == 32:
            ints = struct.unpack("<%di" % (len(raw) // 4), raw)
        else:
            raise WavError("%s: unsupported PCM depth %d" % (path, bits))
        vals = [v / scale for v in ints]
    elif fmt_tag == 3 and bits == 32:
        vals = list(struct.unpack("<%df" % (len(raw) // 4), raw))
    else:
        raise WavError("%s: unsupported format tag %d/%d-bit" % (path, fmt_tag, bits))
    chans = [vals[c::nch] for c in range(nch)]
    fmt = {"tag": fmt_tag, "bits": bits, "nch": nch}
    return chans, sr, fmt


def _unpack_s24(raw):
    out = []
    for i in range(0, len(raw) - 2, 3):
        v = raw[i] | (raw[i + 1] << 8) | (raw[i + 2] << 16)
        if v & 0x800000:
            v -= 0x1000000
        out.append(v)
    return out


def write_wav(path, chans, sr, fmt):
    """Encode channels with the same format read_wav reported. Samples
    that were not modified round-trip bit-exactly."""
    nch = len(chans)
    n = len(chans[0])
    inter = [0.0] * (n * nch)
    for c, data in enumerate(chans):
        inter[c::nch] = data
    if fmt["tag"] == 3:
        payload = struct.pack("<%df" % len(inter), *inter)
        bits = 32
    else:
        bits = fmt["bits"]
        scale = float(1 << (bits - 1))
        ints = [max(-scale, min(scale - 1, round(v * scale))) for v in inter]
        ints = [int(v) for v in ints]
        if bits == 16:
            payload = struct.pack("<%dh" % len(ints), *ints)
        elif bits == 24:
            payload = b"".join(
                struct.pack("<i", v)[:3] for v in ints)
        elif bits == 32:
            payload = struct.pack("<%di" % len(ints), *ints)
        else:
            raise WavError("unsupported PCM depth %d" % bits)
    block = nch * bits // 8
    hdr = struct.pack("<HHIIHH", fmt["tag"], nch, sr, sr * block, block, bits)
    with open(path, "wb") as fh:
        fh.write(b"RIFF" + struct.pack("<I", 4 + 8 + 16 + 8 + len(payload))
                 + b"WAVE" + b"fmt " + struct.pack("<I", 16) + hdr
                 + b"data" + struct.pack("<I", len(payload)) + payload)


# ------------------------------------------------------------- estimation --

def region_bounds(cuts, length):
    pts = sorted(set(c for c in cuts if 0 < c < length))
    edges = [0] + pts + [length]
    return [(edges[i], edges[i + 1]) for i in range(len(edges) - 1)]


def measure_lag_gain(stem, target, a, b, max_lag):
    """Find integer lag d and gain g minimizing
    sum_n (target[n] - g * stem[n - d])^2 over the region [a, b).
    Returns (lag, gain, residual_ratio); lag > 0 means the stem sits
    LATE by that many samples versus the mix."""
    lo, hi = a + max_lag, b - max_lag
    if lo >= hi:
        lo, hi = a, b
    best = None
    t2 = 0.0
    for n in range(lo, hi):
        t2 += target[n] * target[n]
    for d in range(-max_lag, max_lag + 1):
        num = 0.0
        den = 0.0
        for n in range(lo, hi):
            s = stem[n - d]
            num += target[n] * s
            den += s * s
        g = num / den if den > 0.0 else 0.0
        err = t2 - g * num
        if best is None or err < best[0]:
            best = (err, d, g, den)
    err, d, g, den = best
    ratio = (err / t2) ** 0.5 if t2 > 0.0 else 0.0
    return -d, g, ratio


def first_mismatch(mix, stems_placed, tol):
    """First sample index where |mix - sum(placed stems)| exceeds tol."""
    n = len(mix)
    for i in range(n):
        acc = mix[i]
        for st in stems_placed:
            acc -= st[i]
        if acc > tol or acc < -tol:
            return i, acc
    return None, 0.0


def place_stem(stem, length, start_sample, delay_comp):
    """Render a stem onto the mix timeline: stem file sample 0 lands on
    timeline sample (start_sample - delay_comp)."""
    out = [0.0] * length
    off = start_sample - delay_comp
    lo = max(0, -off)
    hi = min(len(stem), length - off)
    for i in range(lo, hi):
        out[i + off] = stem[i]
    return out


# ----------------------------------------------------------------- session --

def load_session(path, stem_names):
    """Declared per-stem start_sample / delay_comp / gain. Missing
    entries default to the nominal 0 / 0 / 1.0."""
    decl = {name: {"start_sample": 0, "delay_comp": 0, "gain": 1.0}
            for name in stem_names}
    if path:
        with open(path) as fh:
            doc = json.load(fh)
        for name, params in doc.get("stems", {}).items():
            if name in decl:
                decl[name].update(params)
    return decl


def load_cuts(path, length):
    if not path:
        return []
    with open(path) as fh:
        doc = json.load(fh)
    return [int(c) for c in doc.get("cuts", []) if 0 < int(c) < length]


# ----------------------------------------------------------------- analyze --

def mono(chans):
    if len(chans) == 1:
        return list(chans[0])
    n = len(chans[0])
    return [sum(ch[c][i] for c in range(len(chans))) / len(chans)
            for i in range(n)]


def load_inputs(mix_path, stem_paths):
    mix_ch, sr, _ = read_wav(mix_path)
    stems = {}
    for p in stem_paths:
        ch, ssr, fmt = read_wav(p)
        if ssr != sr:
            raise WavError("%s: sample rate %d != mix %d" % (p, ssr, sr))
        stems[p] = {"chans": ch, "fmt": fmt}
    return mono(mix_ch), sr, stems


def analyze(mix_path, stem_paths, cuts_path, session_path,
            tol_rel=1e-3, max_lag=8, gain_tol=1e-3):
    mix, sr, stems = load_inputs(mix_path, stem_paths)
    L = len(mix)
    peak = max((abs(v) for v in mix), default=0.0)
    tol = max(1e-6, tol_rel * peak)
    cuts = load_cuts(cuts_path, L)
    decl = load_session(session_path, list(stems))

    placed = {}
    for name, st in stems.items():
        d = decl[name]
        p = place_stem(mono(st["chans"]), L,
                       d["start_sample"], d["delay_comp"])
        g = d["gain"]
        placed[name] = [v * g for v in p]

    first_idx, first_res = first_mismatch(mix, list(placed.values()), tol)

    regions = region_bounds(cuts, L)
    names = list(stems)

    # Iterative joint estimation: a defect in one stem leaks into the
    # others' measurements (mix minus others is the fit target), so
    # correct the placed copies with each pass and re-measure until
    # stable. Cumulative (lag, gain) per stem/region is the repair.
    corrected = {n: list(p) for n, p in placed.items()}
    cumulative = {}
    first_pass = None
    for _ in range(4):
        meas = _measure_all(corrected, mix, regions, names, max_lag, L)
        if first_pass is None:
            first_pass = meas
        changed = False
        for name in names:
            for ri, (a, b) in enumerate(regions):
                lag, gain, _, energy = meas[name][ri]
                if energy < 1e-12 * max(1, b - a):
                    continue
                if lag == 0 and abs(gain - 1.0) <= gain_tol:
                    continue
                key = (name, ri)
                clag, cgain = cumulative.get(key, (0, 1.0))
                cumulative[key] = (clag + lag, cgain * gain)
                seg = corrected[name]
                src = list(seg)
                for i in range(a, b):
                    j = i + lag
                    if j < 0:
                        j = 0
                    elif j >= L:
                        j = L - 1
                    seg[i] = gain * src[j]
                changed = True
        if not changed:
            break

    flagged = []
    for (name, ri), (lag, gain) in sorted(cumulative.items()):
        if lag == 0 and abs(gain - 1.0) <= gain_tol:
            continue
        a, b = regions[ri]
        flagged.append({"stem": name, "region": ri, "start": a, "end": b,
                        "lag": lag, "gain": gain})

    report_regions = []
    for ri, (a, b) in enumerate(regions):
        rentry = {"region": ri, "start": a, "end": b, "stems": {}}
        for name in names:
            lag, gain, ratio, energy = first_pass[name][ri]
            entry = {"lag": lag, "gain": round(gain, 6),
                     "residual_ratio": round(ratio, 6)}
            if energy < 1e-12 * max(1, b - a):
                entry["status"] = "silent"
            elif any(f["stem"] == name and f["region"] == ri
                     for f in flagged):
                entry["status"] = "MISMATCH"
            else:
                entry["status"] = "ok"
            rentry["stems"][name] = entry
        report_regions.append(rentry)

    return {
        "sample_rate": sr,
        "length": L,
        "mix_peak": peak,
        "tolerance": tol,
        "first_mismatch_sample": first_idx,
        "first_mismatch_residual": first_res,
        "flagged": flagged,
        "regions": report_regions,
        "declared": decl,
    }


def _measure_all(placed, mix, regions, names, max_lag, L):
    """Measure every stem in every region against (mix - other stems).
    Returns meas where meas[name][region] is
    (lag, gain, residual_ratio, target_energy)."""
    meas = {n: [None] * len(regions) for n in names}
    for ri, (a, b) in enumerate(regions):
        for name in names:
            tgt = [0.0] * a + list(mix[a:b]) + [0.0] * (L - b)
            for other in names:
                if other == name:
                    continue
                po = placed[other]
                for i in range(a, b):
                    tgt[i] -= po[i]
            lag, gain, ratio = measure_lag_gain(placed[name], tgt,
                                                a, b, max_lag)
            energy = 0.0
            for i in range(a, b):
                energy += tgt[i] * tgt[i]
            meas[name][ri] = (lag, gain, ratio, energy)
    return meas


# --------------------------------------------------------------------- fix --

def fix(mix_path, stem_paths, cuts_path, session_path, out_dir,
        tol_rel=1e-3, max_lag=8, gain_tol=1e-3):
    rep = analyze(mix_path, stem_paths, cuts_path, session_path,
                  tol_rel, max_lag, gain_tol)
    decl = rep["declared"]
    import os
    os.makedirs(out_dir, exist_ok=True)

    by_stem = {}
    for f in rep["flagged"]:
        by_stem.setdefault(f["stem"], []).append(f)

    # Timeline-domain residual target per flagged stem and channel (mix
    # minus the other stems' declared contributions). Used to recover
    # the few edge samples a shift pushes past the stem file boundary -
    # that content exists only in the mix.
    mix_ch, _, _ = read_wav(mix_path)
    L = len(mix_ch[0])
    others_placed = {}
    for other in stem_paths:
        if other in by_stem:
            continue
        d = decl[other]
        ch, _, _ = read_wav(other)
        g = d["gain"]
        others_placed[other] = [
            [v * g for v in place_stem(list(c), L,
                                       d["start_sample"], d["delay_comp"])]
            for c in ch]
    targets = {}
    for name in by_stem:
        tgt = [list(c) for c in mix_ch]
        for p in others_placed.values():
            for c in range(len(tgt)):
                tc, pc = tgt[c], p[c]
                for i in range(L):
                    tc[i] -= pc[i]
        targets[name] = tgt

    fixlog = {"out_dir": out_dir, "stems": {}}
    for name, st in load_stems_raw(stem_paths).items():
        d = decl[name]
        off = d["start_sample"] - d["delay_comp"]
        dgain = d["gain"] if d["gain"] else 1.0
        regions = by_stem.get(name, [])
        chans = [list(c) for c in st["chans"]]
        n = len(chans[0])
        touched = []
        for r in regions:
            lo = max(0, r["start"] - off)
            hi = min(n, r["end"] - off)
            lag = r["lag"]
            gain = r["gain"]
            for c in range(len(chans)):
                orig = st["chans"][c]
                out = chans[c]
                for i in range(lo, hi):
                    src = i + lag
                    if 0 <= src < n:
                        out[i] = gain * orig[src]
                    else:
                        t = i + off
                        out[i] = (targets[name][c][t] / dgain
                                  if 0 <= t < L else 0.0)
            touched.append([lo, hi])
        if not regions:
            continue
        out_path = os.path.join(out_dir, os.path.basename(name))
        write_wav(out_path, chans, st["sr"], st["fmt"])
        fixlog["stems"][name] = {
            "written": out_path,
            "repaired_sample_ranges": touched,
            "regions": [{"start": r["start"], "end": r["end"],
                         "lag": r["lag"],
                         "gain": round(r["gain"], 6)} for r in regions],
        }
    return rep, fixlog


def load_stems_raw(stem_paths):
    out = {}
    for p in stem_paths:
        ch, sr, fmt = read_wav(p)
        out[p] = {"chans": ch, "sr": sr, "fmt": fmt}
    return out


# --------------------------------------------------------------------- cli --

def _print_summary(rep):
    fm = rep["first_mismatch_sample"]
    if fm is None:
        print("resynthesis matches mix within tolerance %.3e" % rep["tolerance"])
    else:
        print("first inconsistent sample: %d (residual %+.6f, tol %.3e)"
              % (fm, rep["first_mismatch_residual"], rep["tolerance"]))
    for f in rep["flagged"]:
        print("  MISMATCH %-24s region [%d, %d)  lag=%+d  gain=%.6f"
              % (f["stem"], f["start"], f["end"], f["lag"], f["gain"]))


def main(argv=None):
    ap = argparse.ArgumentParser(prog="stemalign",
                                 description=__doc__.splitlines()[0])
    sub = ap.add_subparsers(dest="cmd", required=True)
    for name in ("analyze", "fix"):
        p = sub.add_parser(name)
        p.add_argument("--mix", required=True)
        p.add_argument("--stems", nargs="+", required=True)
        p.add_argument("--cuts", help="JSON file with cut points")
        p.add_argument("--session", help="JSON with declared stem params")
        p.add_argument("--tol", type=float, default=1e-3,
                       help="residual tolerance relative to mix peak")
        p.add_argument("--max-lag", type=int, default=8)
        p.add_argument("--gain-tol", type=float, default=1e-3)
        p.add_argument("--json", help="write full report to this file")
        if name == "fix":
            p.add_argument("--out-dir", default="fixed")
    args = ap.parse_args(argv)

    if args.cmd == "analyze":
        rep = analyze(args.mix, args.stems, args.cuts, args.session,
                      args.tol, args.max_lag, args.gain_tol)
        _print_summary(rep)
        if args.json:
            with open(args.json, "w") as fh:
                json.dump(rep, fh, indent=2)
        return 1 if rep["flagged"] else 0
    else:
        rep, fixlog = fix(args.mix, args.stems, args.cuts, args.session,
                          args.out_dir, args.tol, args.max_lag, args.gain_tol)
        _print_summary(rep)
        for name, info in fixlog["stems"].items():
            print("  repaired %s -> %s  ranges=%s"
                  % (name, info["written"],
                     info["repaired_sample_ranges"]))
        if args.json:
            with open(args.json, "w") as fh:
                json.dump({"analysis": rep, "fix": fixlog}, fh, indent=2)
        return 1 if rep["flagged"] else 0


if __name__ == "__main__":
    sys.exit(main())
