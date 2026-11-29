"""Write migration plans as JSON, CSV, Markdown, and CMX 3600 EDL."""

from __future__ import annotations

import csv
import io
import json
from pathlib import Path
import re

from .models import MigrationIssue, MigrationPlan
from .timecode import TimecodeRate


OUTPUT_FILES = (
    "migration_plan.json",
    "migrated_dialogue.edl",
    "migrated_events.csv",
    "dropped_events.csv",
    "remix_markers.csv",
    "migration_report.md",
)


def _tc(rate: TimecodeRate, frames: int | None) -> str:
    return rate.format(frames) if frames is not None else "-"


def _cell(value: object) -> str:
    return str(value).replace("|", "\\|").replace("\n", " ")


def _issues_by_action(plan: MigrationPlan, action: str) -> list[MigrationIssue]:
    return [issue for issue in plan.issues if issue.action == action]


def _issue_record(plan: MigrationPlan, issue: MigrationIssue) -> tuple[int | None, int | None]:
    if issue.new_record is not None:
        return issue.new_record.begin, issue.new_record.end
    for segment in plan.segments:
        if segment.id == issue.segment_id:
            return segment.record.begin, segment.record.end
    return None, None


def _issue_row(plan: MigrationPlan, issue: MigrationIssue) -> list[str]:
    rate = plan.rate
    begin, end = _issue_record(plan, issue)
    return [
        issue.code,
        issue.severity,
        issue.action,
        issue.segment_id or "-",
        _tc(rate, issue.source.begin if issue.source else None),
        _tc(rate, issue.source.end if issue.source else None),
        _tc(rate, issue.old_record.begin if issue.old_record else None),
        _tc(rate, issue.old_record.end if issue.old_record else None),
        _tc(rate, begin),
        _tc(rate, end),
        ",".join(str(number) for number in issue.edl_events) or "-",
        issue.message,
        json.dumps(issue.details, ensure_ascii=False, sort_keys=True)
        if issue.details
        else "",
    ]


def _action_table(plan: MigrationPlan, action: str) -> list[str]:
    issues = _issues_by_action(plan, action)
    if not issues:
        return ["None.", ""]
    lines = [
        "| Event | Code | Source | Old record | New record | Action detail |",
        "|---|---|---|---|---|---|",
    ]
    for issue in issues:
        new_begin, new_end = _issue_record(plan, issue)
        lines.append(
            "| {event} | {code} | {source} | {old} | {new} | {message} |".format(
                event=_cell(issue.segment_id or "-"),
                code=_cell(issue.code),
                source=(
                    f"{_tc(plan.rate, issue.source.begin)} - "
                    f"{_tc(plan.rate, issue.source.end)}"
                    if issue.source
                    else "-"
                ),
                old=(
                    f"{_tc(plan.rate, issue.old_record.begin)} - "
                    f"{_tc(plan.rate, issue.old_record.end)}"
                    if issue.old_record
                    else "-"
                ),
                new=(
                    f"{_tc(plan.rate, new_begin)} - {_tc(plan.rate, new_end)}"
                    if new_begin is not None
                    else "-"
                ),
                message=_cell(issue.message),
            )
        )
    lines.append("")
    return lines


def render_markdown(plan: MigrationPlan, title: str = "") -> str:
    counts = plan.counts()
    heading = title or "Dialogue Premix Migration"
    lines = [
        f"# {heading}",
        "",
        "## Sequence",
        "",
        f"- Frame rate: `{plan.rate.fps}` fps "
        f"({'drop-frame' if plan.rate.drop_frame else 'non-drop'})",
        f"- Picture span: `{_tc(plan.rate, plan.picture_start)}` to "
        f"`{_tc(plan.rate, plan.picture_end)}` "
        f"({plan.picture_end - plan.picture_start} frames)",
        f"- EDL: `{plan.source_edl}`",
        f"- Audio segments: `{plan.audio_source}`",
        "",
        "## Summary",
        "",
        "| Migrated segments | Dropped events | Re-record items | Remix items | Review items | Crossfade candidates |",
        "|---:|---:|---:|---:|---:|---:|",
        f"| {counts['migrated_segments']} | {counts['dropped_events']} | "
        f"{counts['rerecord']} | {counts['remix']} | {counts['review']} | "
        f"{counts['crossfade_candidates']} |",
        "",
        "## Re-record Queue",
        "",
        "These events cannot be made correct by editing the existing premix alone.",
        "",
        *_action_table(plan, "rerecord"),
        "## Remix Queue",
        "",
        "Event audio may exist, but fades, crossfades, splits, or edit balance need work.",
        "",
        *_action_table(plan, "remix"),
        "## Review Queue",
        "",
        *_action_table(plan, "review"),
        "## Dropped Events",
        "",
    ]
    if plan.dropped:
        lines.extend(
            [
                "| Event | Source | Old record | Reason |",
                "|---|---|---|---|",
            ]
        )
        for event in plan.dropped:
            lines.append(
                "| {id} | {source} | {old} | {reason}: {message} |".format(
                    id=_cell(event.id),
                    source=(
                        f"{_tc(plan.rate, event.source.begin)} - "
                        f"{_tc(plan.rate, event.source.end)}"
                        if event.source
                        else "-"
                    ),
                    old=(
                        f"{_tc(plan.rate, event.old_record.begin)} - "
                        f"{_tc(plan.rate, event.old_record.end)}"
                        if event.old_record
                        else "-"
                    ),
                    reason=_cell(event.reason),
                    message=_cell(event.message),
                )
            )
        lines.append("")
    else:
        lines.extend(["None.", ""])

    lines.extend(
        [
            "## Migrated Timeline",
            "",
        ]
    )
    if plan.segments:
        lines.extend(
            [
                "| New event | Origin | Status | Source | Old record | New record | EDL | Stretch |",
                "|---|---|---|---|---|---|---|---:|",
            ]
        )
        for segment in plan.segments:
            lines.append(
                "| {id} | {origin} | {status} | {source} | {old} | {record} | {edl} | {stretch:.3f} |".format(
                    id=_cell(segment.id),
                    origin=_cell(segment.origin_id),
                    status=_cell(segment.status),
                    source=(
                        f"{_tc(plan.rate, segment.source.begin)} - "
                        f"{_tc(plan.rate, segment.source.end)}"
                    ),
                    old=(
                        f"{_tc(plan.rate, segment.old_record.begin)} - "
                        f"{_tc(plan.rate, segment.old_record.end)}"
                        if segment.old_record
                        else "-"
                    ),
                    record=(
                        f"{_tc(plan.rate, segment.record.begin)} - "
                        f"{_tc(plan.rate, segment.record.end)}"
                    ),
                    edl=", ".join(str(number) for number in segment.edl_events),
                    stretch=segment.time_stretch,
                )
            )
        lines.append("")
    else:
        lines.extend(["None.", ""])

    lines.extend(["## Crossfade Candidates", ""])
    if plan.crossfades:
        lines.extend(
            [
                "These are re-anchored suggestions only. Every candidate requires remix and manual handle selection.",
                "",
                "| Left | Right | New record | Duration | Source |",
                "|---|---|---|---:|---|",
            ]
        )
        for crossfade in plan.crossfades:
            lines.append(
                "| {left} | {right} | {begin} - {end} | {duration} | {source} |".format(
                    left=_cell(crossfade.left_segment_id),
                    right=_cell(crossfade.right_segment_id),
                    begin=_tc(plan.rate, crossfade.record_in),
                    end=_tc(plan.rate, crossfade.record_out),
                    duration=crossfade.duration_frames,
                    source=_cell(crossfade.source),
                )
            )
        lines.append("")
    else:
        lines.extend(
            [
                "None. Legacy fades or overlaps are still listed in the remix queue.",
                "",
            ]
        )

    lines.extend(
        [
            "## Policy Checks",
            "",
            "- Every migrated segment keeps `time_stretch = 1.000`.",
            "- Event placement comes from discrete source/record intervals in the new EDL.",
            "- No old record-time crossfade is copied verbatim.",
            "- Source audio outside the new cut is not synthesized or stretched.",
            "",
        ]
    )
    return "\n".join(lines)


def render_audio_edl(plan: MigrationPlan, title: str = "MIGRATED_DIALOGUE") -> str:
    lines = [
        f"TITLE: {title}",
        f"FCM: {'DROP FRAME' if plan.rate.drop_frame else 'NON-DROP FRAME'}",
        "",
    ]
    for number, segment in enumerate(plan.segments, start=1):
        reel = re.sub(r"[^A-Za-z0-9_.-]+", "_", segment.reel.strip()) or "AX"
        reel = reel[:8]
        track = segment.track.upper() or "A"
        if not track.startswith("A"):
            track = "A"
        lines.append(
            f"{number:03d}  {reel:<8} {track:<5} C        "
            f"{plan.rate.format(segment.source.begin)} "
            f"{plan.rate.format(segment.source.end)} "
            f"{plan.rate.format(segment.record.begin)} "
            f"{plan.rate.format(segment.record.end)}"
        )
        if segment.name:
            lines.append(f"* FROM CLIP NAME: {segment.name}")
        issue_text = ",".join(segment.issue_codes) or "none"
        lines.append(
            f"* MIGRATION: origin={segment.origin_id}; "
            f"status={segment.status}; issues={issue_text}; stretch=1.000"
        )
    return "\n".join(lines) + "\n"


def _csv_text(header: list[str], rows: list[list[object]]) -> str:
    output = io.StringIO(newline="")
    writer = csv.writer(output, lineterminator="\n")
    writer.writerow(header)
    writer.writerows(rows)
    return output.getvalue()


def render_events_csv(plan: MigrationPlan) -> str:
    rows: list[list[object]] = []
    for segment in plan.segments:
        rows.append(
            [
                segment.id,
                segment.origin_id,
                segment.name,
                segment.reel,
                segment.track,
                segment.status,
                plan.rate.format(segment.source.begin),
                plan.rate.format(segment.source.end),
                _tc(
                    plan.rate,
                    segment.old_record.begin if segment.old_record else None,
                ),
                _tc(
                    plan.rate,
                    segment.old_record.end if segment.old_record else None,
                ),
                plan.rate.format(segment.record.begin),
                plan.rate.format(segment.record.end),
                (
                    segment.record.begin - segment.old_record.begin
                    if segment.old_record
                    else ""
                ),
                segment.record.duration,
                ",".join(str(number) for number in segment.edl_events),
                f"{segment.time_stretch:.3f}",
                ",".join(segment.issue_codes),
                segment.notes,
            ]
        )
    return _csv_text(
        [
            "id",
            "origin_id",
            "name",
            "reel",
            "track",
            "status",
            "source_in",
            "source_out",
            "old_record_in",
            "old_record_out",
            "record_in",
            "record_out",
            "record_shift_frames",
            "duration_frames",
            "edl_events",
            "time_stretch",
            "issue_codes",
            "notes",
        ],
        rows,
    )


def render_dropped_csv(plan: MigrationPlan) -> str:
    rows: list[list[object]] = []
    for event in plan.dropped:
        rows.append(
            [
                event.id,
                event.name,
                event.reason,
                event.message,
                _tc(plan.rate, event.source.begin if event.source else None),
                _tc(plan.rate, event.source.end if event.source else None),
                _tc(plan.rate, event.old_record.begin if event.old_record else None),
                _tc(plan.rate, event.old_record.end if event.old_record else None),
            ]
        )
    return _csv_text(
        [
            "id",
            "name",
            "reason",
            "message",
            "source_in",
            "source_out",
            "old_record_in",
            "old_record_out",
        ],
        rows,
    )


def render_markers_csv(plan: MigrationPlan) -> str:
    rows = [_issue_row(plan, issue) for issue in plan.issues]
    for crossfade in plan.crossfades:
        rows.append(
            [
                "CROSSFADE_CANDIDATE",
                "warning",
                "remix",
                f"{crossfade.left_segment_id}/{crossfade.right_segment_id}",
                "-",
                "-",
                "-",
                "-",
                plan.rate.format(crossfade.record_in),
                plan.rate.format(crossfade.record_out),
                "-",
                "Re-anchored crossfade candidate; use source handles and remix.",
                json.dumps(
                    {
                        "duration_frames": crossfade.duration_frames,
                        "source": crossfade.source,
                    },
                    ensure_ascii=False,
                    sort_keys=True,
                ),
            ]
        )
    return _csv_text(
        [
            "code",
            "severity",
            "action",
            "segment_id",
            "source_in",
            "source_out",
            "old_record_in",
            "old_record_out",
            "new_record_in",
            "new_record_out",
            "edl_events",
            "message",
            "details",
        ],
        rows,
    )


def write_outputs(
    plan: MigrationPlan,
    out_dir: str | Path,
    title: str = "",
) -> dict[str, Path]:
    out_dir = Path(out_dir)
    out_dir.mkdir(parents=True, exist_ok=True)
    paths = {name: out_dir / name for name in OUTPUT_FILES}
    paths["migration_plan.json"].write_text(
        json.dumps(plan.to_dict(), indent=2, ensure_ascii=False) + "\n",
        encoding="utf-8",
    )
    paths["migrated_dialogue.edl"].write_text(
        render_audio_edl(plan, title=title or "MIGRATED_DIALOGUE"), encoding="utf-8"
    )
    paths["migrated_events.csv"].write_text(
        render_events_csv(plan), encoding="utf-8"
    )
    paths["dropped_events.csv"].write_text(
        render_dropped_csv(plan), encoding="utf-8"
    )
    paths["remix_markers.csv"].write_text(
        render_markers_csv(plan), encoding="utf-8"
    )
    paths["migration_report.md"].write_text(
        render_markdown(plan, title=title), encoding="utf-8"
    )
    return paths
