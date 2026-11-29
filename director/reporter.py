"""Renders a :class:`MacroReport` as a step-by-step execution table."""

from __future__ import annotations

import json

from .models import MacroReport, MacroStatus

_STATUS_TEXT = {
    "PRECHECK_FAILED": "前置检查失败(未执行)",
    "COMMITTED": "事务已提交",
    "ROLLED_BACK": "已回滚到最后完整场景",
    "ROLLBACK_FAILED": "回滚失败(需人工接管)",
    "SKIPPED": "未执行",
    "RETRYING": "重试中",
    "COMMITTED": "事务已提交(每步均读回确认)",
    "FAILED": "失败",
    "COMPENSATED": "已补偿回滚",
    "COMPENSATE_FAILED": "补偿失败",
}


def _zh(value: str) -> str:
    return _STATUS_TEXT.get(value, value)


def render_text(report: MacroReport) -> str:
    lines = [
        f"宏事务: {report.macro_name}",
        f"事务结果: {report.status.value} — {_zh(report.status.value)}",
        f"执行前场景: {report.baseline.to_dict()}",
        f"执行后场景: {report.final.to_dict()}",
    ]
    if report.failure:
        lines.append(f"失败原因: {report.failure}")
    lines.append("")
    lines.append("每一步执行结果:")
    lines.append(
        f"  {'#':<2} {'步骤':<22} {'动作':<13} {'结果':<10} "
        f"{'尝试次数':<8} 说明"
    )
    for index, result in enumerate(report.results, start=1):
        row = result.as_row()
        lines.append(
            f"  {index:<2} {row['step']:<22} {row['action']:<13} "
            f"{result.status.value:<10} {row['attempts']:<8} {row['detail']}"
        )
        lines.append(
            f"       场景变化: {row['before']} -> {row['after']}"
        )
    return "\n".join(lines)


def render_json(report: MacroReport) -> str:
    payload = {
        "macro": report.macro_name,
        "status": report.status.value,
        "baseline": report.baseline.to_dict(),
        "final": report.final.to_dict(),
        "failure": report.failure,
        "steps": [result.as_row() for result in report.results],
    }
    return json.dumps(payload, ensure_ascii=False, indent=2)


def committed(report: MacroReport) -> bool:
    return report.status == MacroStatus.COMMITTED
