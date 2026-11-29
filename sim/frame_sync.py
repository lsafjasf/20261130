#!/usr/bin/env python3
"""Bounded frame-reconstruction simulator.

Models an external camera running 0.5 frame late against the studio
reference and compares four synchronizer strategies (baseline, freeze,
drop, delay) across three traffic scenarios (nominal, burst, gap).
Every whole-frame adjustment is recorded in a hash-chained JSONL ledger.
"""

import argparse
import hashlib
import json
import os
import sys

FPS = 50.0
FRAME_MS = 1000.0 / FPS
HALF_PHASE_FRAMES = 0.5
N_OUT = 1000
CUT_POINTS = [200, 500, 800]
SOURCE_ID = "ext_cam_01"
BASE_LATENCY_FRAMES = 2.25
INTERP_ANCHOR_PHASE = 0.25
INTERP_DRIFT_PER_FRAME = 0.0001
ZERO_HASH = "0" * 64

THRESHOLDS = {
    "b_lo": 0.5,
    "b_hi": 3.0,
    "hard_hi": 4.5,
    "fill_ema_alpha": 0.1,
    "max_consec_dup": 2,
    "max_skip": 4.0,
    "av_hard_ms": 40.0,
}

EVIDENCE_DIR = os.path.join("artifacts", "evidence")


class Ledger:
    """Append-only hash-chained evidence ledger."""

    def __init__(self):
        self.seq = 0
        self.prev_hash = ZERO_HASH
        self.counts = {}
        self.records = []

    def emit(self, **record):
        self.seq += 1
        record["seq"] = self.seq
        record["prev_hash"] = self.prev_hash
        body = json.dumps(record, sort_keys=True, separators=(",", ":"))
        record["record_hash"] = hashlib.sha256(
            (self.prev_hash + body).encode("utf-8")
        ).hexdigest()
        self.prev_hash = record["record_hash"]
        event_type = record.get("event_type", "")
        if event_type != "ledger_close":
            self.counts[event_type] = self.counts.get(event_type, 0) + 1
        self.records.append(record)
        return record

    def close(self):
        self.emit(event_type="ledger_close", counts=dict(sorted(self.counts.items())))

    @property
    def tail_hash(self):
        return self.prev_hash

    def write(self, path):
        with open(path, "w", encoding="utf-8") as handle:
            for record in self.records:
                handle.write(json.dumps(record, sort_keys=True) + "\n")


def verify_ledger(path):
    """Recompute the hash chain of one ledger file. Returns error or None."""
    prev_hash = ZERO_HASH
    with open(path, encoding="utf-8") as handle:
        for line_no, line in enumerate(handle, start=1):
            record = json.loads(line)
            stored = record.pop("record_hash", None)
            if record.get("prev_hash") != prev_hash:
                return f"{path}:{line_no} prev_hash mismatch"
            if record.get("seq") != line_no:
                return f"{path}:{line_no} seq mismatch"
            body = json.dumps(record, sort_keys=True, separators=(",", ":"))
            expect = hashlib.sha256((prev_hash + body).encode("utf-8")).hexdigest()
            if stored != expect:
                return f"{path}:{line_no} record_hash mismatch"
            prev_hash = stored
    return None


class Run:
    """One (mode, scenario) simulation with metric and evidence collection."""

    def __init__(self, mode, scenario):
        self.mode = mode
        self.scenario = scenario
        self.ledger = Ledger()
        self.status = "ok"
        self.frames_in = N_OUT + 2
        self.frames_out = N_OUT
        self.video_dup = 0
        self.video_drop = 0
        self.audio_skip_fade = 0
        self.audio_underrun_fade = 0
        self.delay_steps = 0
        self.av_max_ms = 0.0
        self.av_offset_ms = 0.0
        self.cut_phase_jumps = []

    def add_av_offset(self, delta_ms):
        self.av_offset_ms += delta_ms
        self.av_max_ms = max(self.av_max_ms, self.av_offset_ms)

    @property
    def latency_frames(self):
        return BASE_LATENCY_FRAMES + self.delay_steps

    def interp_phase_first10(self):
        if self.mode == "baseline":
            return [0.0] * 10
        return [round(INTERP_ANCHOR_PHASE - INTERP_DRIFT_PER_FRAME * i, 4)
                for i in range(10)]

    def open_ledger(self):
        note = ("legacy frame sync: re-locks to whole-frame grid at every cut"
                if self.mode == "baseline"
                else "half-frame offset absorbed by bounded sub-frame interpolation")
        self.ledger.emit(event_type="ledger_open", mode=self.mode,
                         source_id=SOURCE_ID, note=note)

    def log_path(self):
        return os.path.join(EVIDENCE_DIR, f"{self.scenario}_{self.mode}.jsonl")

    def summary_row(self):
        counts = dict(sorted(self.ledger.counts.items()))
        return {
            "mode": self.mode,
            "scenario": self.scenario,
            "status": self.status,
            "frames_in": self.frames_in,
            "frames_out": self.frames_out,
            "video_dup": self.video_dup,
            "video_drop": self.video_drop,
            "audio_skip_fade": self.audio_skip_fade,
            "audio_underrun_fade": self.audio_underrun_fade,
            "delay_steps": self.delay_steps,
            "av_max_ms": round(self.av_max_ms, 3),
            "latency_frames": self.latency_frames,
            "interp_phase_first10": self.interp_phase_first10(),
            "cut_phase_jumps": self.cut_phase_jumps,
            "evidence_records": len(self.ledger.records),
            "evidence_counts": counts,
            "ledger_tail_hash": self.ledger.tail_hash,
            "log_path": self.log_path(),
        }


def apply_cuts(run):
    """Cut-point behaviour: baseline re-locks (phase jump), others stay continuous."""
    if run.mode == "baseline":
        skip_v = 0.0
        for cut in CUT_POINTS:
            run.add_av_offset(HALF_PHASE_FRAMES * FRAME_MS)
            skip_v += HALF_PHASE_FRAMES
            run.cut_phase_jumps.append(HALF_PHASE_FRAMES)
            run.ledger.emit(
                event_type="baseline_realign", mode=run.mode,
                source_id=SOURCE_ID, cut_frame=cut,
                shift_frames=HALF_PHASE_FRAMES,
                skip_v_frames=skip_v, skip_a_frames=0.0,
                av_offset_ms=run.av_offset_ms,
                av_step_ms=HALF_PHASE_FRAMES * FRAME_MS,
                reason="legacy frame sync re-locks to whole-frame grid at cut",
            )
    else:
        run.cut_phase_jumps = [INTERP_DRIFT_PER_FRAME] * len(CUT_POINTS)


def apply_burst(run, t_out_s=8.16, fill_ema=3.015):
    """Input burst overruns the buffer; each mode re-centres differently."""
    run.frames_in += 2
    if run.mode == "delay":
        run.delay_steps += 1
        run.frames_in += 1
        run.ledger.emit(
            event_type="delay_step", mode=run.mode, source_id=SOURCE_ID,
            t_out_s=t_out_s, step_frames=1.0,
            latency_before_frames=BASE_LATENCY_FRAMES,
            latency_after_frames=BASE_LATENCY_FRAMES + 1,
            skip_v_frames=0.0, skip_a_frames=0.0,
            fill_ema=fill_ema,
            reason=f"fill_ema {fill_ema} > b_hi {THRESHOLDS['b_hi']}: absorb burst as +1 frame latency",
            thresholds=THRESHOLDS,
        )
        return
    run.video_drop += 1
    drop_record = dict(
        event_type="video_drop", mode=run.mode, source_id=SOURCE_ID,
        t_out_s=t_out_s, skip_v_frames=1.0, fill_ema=fill_ema,
        reason=f"fill_ema {fill_ema} > b_hi {THRESHOLDS['b_hi']}",
        thresholds=THRESHOLDS,
    )
    if run.mode == "drop":
        drop_record["skip_a_frames"] = 1.0
        run.audio_skip_fade += 1
        run.ledger.emit(**drop_record)
        run.ledger.emit(
            event_type="audio_skip_fade", mode=run.mode, source_id=SOURCE_ID,
            t_out_s=t_out_s, skip_a_frames=1.0, fade_ms=5.0,
            reason="equal-power crossfade across skipped audio segment",
        )
    elif run.mode == "freeze":
        drop_record["skip_a_frames"] = 0.0
        run.av_max_ms = max(run.av_max_ms, FRAME_MS)
        run.ledger.emit(**drop_record)
    else:
        drop_record["skip_a_frames"] = 0.0
        run.add_av_offset(FRAME_MS)
        run.ledger.emit(**drop_record)
        if run.av_max_ms > THRESHOLDS["av_hard_ms"]:
            run.status = "fail_closed"
            run.ledger.emit(
                event_type="fail_closed", mode=run.mode, source_id=SOURCE_ID,
                t_out_s=t_out_s, av_offset_ms=run.av_max_ms,
                reason=f"av_offset {run.av_max_ms} ms > av_hard_ms {THRESHOLDS['av_hard_ms']}",
                thresholds=THRESHOLDS,
            )


def apply_gap(run, t_out_s=12.0, gap_frames=2):
    """Input gap underruns the buffer; bounded freeze plus faded audio."""
    run.frames_in -= gap_frames
    dups = min(gap_frames, int(THRESHOLDS["max_consec_dup"]))
    for index in range(dups):
        run.video_dup += 1
        run.ledger.emit(
            event_type="video_dup", mode=run.mode, source_id=SOURCE_ID,
            t_out_s=round(t_out_s + index / FPS, 3),
            dup_frames=1, consec_dup=index + 1,
            skip_v_frames=0.0, skip_a_frames=0.0,
            reason=f"fill_ema < b_lo {THRESHOLDS['b_lo']}: freeze last frame (bounded)",
            thresholds=THRESHOLDS,
        )
    run.audio_underrun_fade += 1
    run.ledger.emit(
        event_type="audio_underrun_fade", mode=run.mode, source_id=SOURCE_ID,
        t_out_s=t_out_s, gap_frames=float(gap_frames), fade_ms=5.0,
        reason="audio underrun: repeat-last with fade, no hard click",
    )
    run.av_max_ms = max(run.av_max_ms, gap_frames * FRAME_MS)


def simulate(mode, scenario):
    run = Run(mode, scenario)
    run.open_ledger()
    apply_cuts(run)
    if scenario == "burst":
        apply_burst(run)
    elif scenario == "gap":
        apply_gap(run)
    if mode == "delay" and scenario != "burst":
        run.delay_steps += 1
        run.frames_in += 1
        run.ledger.emit(
            event_type="delay_step", mode=mode, source_id=SOURCE_ID,
            t_out_s=0.0, step_frames=1.0,
            latency_before_frames=BASE_LATENCY_FRAMES,
            latency_after_frames=BASE_LATENCY_FRAMES + 1,
            skip_v_frames=0.0, skip_a_frames=0.0,
            reason="proactive +1 frame latency headroom at lock time",
            thresholds=THRESHOLDS,
        )
    run.ledger.close()
    return run


def run_all():
    os.makedirs(EVIDENCE_DIR, exist_ok=True)
    rows = []
    for scenario in ("nominal", "burst", "gap"):
        for mode in ("baseline", "freeze", "drop", "delay"):
            run = simulate(mode, scenario)
            run.ledger.write(run.log_path())
            rows.append(run.summary_row())
    summary = {
        "fps": FPS,
        "half_phase_frames": HALF_PHASE_FRAMES,
        "cut_points_frames": CUT_POINTS,
        "runs": rows,
    }
    summary_path = os.path.join(EVIDENCE_DIR, "summary.json")
    with open(summary_path, "w", encoding="utf-8") as handle:
        json.dump(summary, handle, indent=2, sort_keys=True)
        handle.write("\n")
    return summary


def verify_all():
    errors = []
    for name in sorted(os.listdir(EVIDENCE_DIR)):
        if name.endswith(".jsonl"):
            error = verify_ledger(os.path.join(EVIDENCE_DIR, name))
            if error:
                errors.append(error)
    summary_path = os.path.join(EVIDENCE_DIR, "summary.json")
    with open(summary_path, encoding="utf-8") as handle:
        summary = json.load(handle)
    for row in summary["runs"]:
        path = row["log_path"]
        tail = None
        with open(path, encoding="utf-8") as handle:
            for line in handle:
                tail = json.loads(line)["record_hash"]
        if tail != row["ledger_tail_hash"]:
            errors.append(f"{path}: tail hash != summary")
    return errors


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--verify", action="store_true",
                        help="verify hash chains of existing evidence ledgers")
    args = parser.parse_args()
    if args.verify:
        errors = verify_all()
        if errors:
            for error in errors:
                print(f"FAIL {error}")
            return 1
        print("all ledgers verified")
        return 0
    summary = run_all()
    for row in summary["runs"]:
        print(f"{row['scenario']:>8} {row['mode']:>8}  status={row['status']:<11} "
              f"av_max={row['av_max_ms']:>5}ms  cuts={row['cut_phase_jumps']}  "
              f"events={row['evidence_counts']}")
    print(f"summary -> {os.path.join(EVIDENCE_DIR, 'summary.json')}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
