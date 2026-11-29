# dialogue-remap

Frame-accurate dialogue premix reconform after a picture recut.

The tool reads a new CMX 3600 EDL plus the old dialogue segments, remaps every
surviving sound event through source timecode, and produces a new audio EDL,
machine-readable plan, and review queues. It never linearly stretches a track to
fit the new sequence.

## Quick Start

No third-party dependencies are required.

```bash
./dialogue-remap \
  --edl examples/recut_v7.edl \
  --segments examples/dialogue_premix_old.csv \
  --fps 25 \
  --out migration-out
```

Or install the package entry point:

```bash
python3 -m pip install -e .
dialogue-remap --edl cut.edl --segments old_premix.csv --out migration-out
```

The default timecode rate is 25 fps. Use `--fps 24`, `--fps 30`, etc. as needed.
`--drop-frame` and `--non-drop-frame` override the EDL's `FCM` header. By default,
the `V` track is treated as picture. Pass `--track V2` (repeatable or
comma-separated) when the recut uses another video track.

## Input: New Picture EDL

The EDL must contain source and record timecodes for each picture event:

```text
TITLE: RECUT_V7
FCM: NON-DROP FRAME

001  A001     V     C        01:00:00:00 01:00:04:00 01:00:00:00 01:00:04:00
* FROM CLIP NAME: 01A_INTRO
002  A002     V     D    025 01:10:00:00 01:10:03:00 01:00:04:00 01:00:07:00
```

`* FROM CLIP NAME` and `* SOURCE FILE` metadata are used as fallback match keys.
Speed effects are not reconformed: a matching event with different source and
record durations is marked for remix rather than resampled.

## Input: Old Audio Segments

CSV, JSON, and JSON Lines are accepted. A CSV premix export can be as simple as:

```csv
event_id,clip_name,reel,source_in,source_out,record_in,record_out,fade_in,fade_out
D001,01A_INTRO,A001,01:00:00:00,01:00:07:00,01:00:00:00,01:00:07:00,0,12
D002,02B_REACTION,A002,01:10:00:00,01:10:03:00,01:00:07:00,01:00:10:00,12,0
```

`source_in/source_out` are required for automatic reconform. `record_in/record_out`
describe the **old** timeline and are used for reporting and legacy-crossfade
detection only. They are never used as an offset into the new sequence.

Common aliases are accepted, including `event_id`, `segment_id`, `clip_name`,
`source_reel`, `src_in`, `src_out`, `old_timeline_in`, `old_timeline_out`,
`xfade_in`, and `xfade_out`. Fades may be frame counts or durations such as
`00:00:00:12`.

JSON may be an array, or an object containing `segments`, `audio_segments`,
`events`, or `clips`.

## Mapping Rules

1. Events are matched to new EDL clips by reel, clip name, or source file.
2. Each source-time overlap creates a 1:1 frame offset into the new record
   timeline. Source and record durations always remain equal.
3. Audio across a recut is split at the new edit boundary. Contiguous pieces from
   the same source and record run are merged, preserving all EDL event numbers.
4. A sound event whose source is no longer in the EDL is dropped, not shifted.
5. Missing source inside an otherwise surviving event becomes a re-record marker.
6. Old fades and crossfades are never copied by record time. They are remix
   markers; a crossfade candidate may be re-anchored at the new cut, still marked
   `requires_remix: true`.
7. Reused source media is not guessed. Ambiguous mappings are dropped and placed
   in the review queue.
8. No global or per-track time stretch is applied. Every migrated segment carries
   `time_stretch: 1.0`.

## Outputs

`migration-out/` contains:

| File | Purpose |
|---|---|
| `migration_plan.json` | Complete machine-readable mapping, drops, issues, and crossfade candidates |
| `migrated_dialogue.edl` | CMX 3600 audio EDL with constant-speed migrated segments |
| `migrated_events.csv` | DAW/production-friendly new timeline table |
| `dropped_events.csv` | Events that do not survive the recut |
| `remix_markers.csv` | Re-record, remix, and review markers |
| `migration_report.md` | Human review report with separate queues |

Exit codes:

- `0`: plan generated
- `1`: `--strict` was used and at least one dropped event or migration marker exists
- `2`: invalid input or output failure

## Status and Marker Codes

- `RERECORD_SOURCE_GAP`: source audio is interrupted inside the new cut.
- `RERECORD_SOURCE_NOT_IN_NEW_EDL`: the source clip is absent from the EDL.
- `RERECORD_SOURCE_REFERENCE_REQUIRED`: the audio event has no source timecodes.
- `REMIX_LEGACY_FADE_OR_CROSSFADE`: old fade/crossfade timing must be rebuilt.
- `REMIX_LEGACY_CROSSFADE_PAIR`: an old overlap crossfade was detected.
- `REMIX_SPLIT_ACROSS_RECUT`: one event maps to multiple timeline regions.
- `REMIX_SPEED_EDIT_UNSUPPORTED`: only a speed-changed EDL match exists.
- `REVIEW_AMBIGUOUS_SOURCE_REUSE`: the same media appears at multiple positions.
- `TRIM_AT_NEW_EDIT_BOUNDARY`: the new cut uses less source; no stretch is applied.

## Tests

```bash
PYTHONPATH=src python3 -m unittest discover -s tests -v
```

## Scope

This tool produces a conform plan and review markers; it does not render or
automatically apply audio crossfades. New crossfade durations are suggestions and
still require source handles, room-tone checks, and a mixer's decision.
