"""Render audit results as JSON or a human-readable text report."""

import json

SEVERITY_LABEL = {"error": "错误", "warning": "警告", "info": "提示"}


def result_to_dict(result):
    return {
        "session": result.session,
        "fold_standard": result.standard,
        "master": {
            "peak_dbfs": result.master_peak_dbfs,
            "peak_ceiling_dbfs": result.peak_ceiling_dbfs,
            "peak_pass": result.peak_pass,
            "note": "峰值达标不代表声像正确；请同时看相关表/相位表",
        },
        "subbuses": [
            {
                "name": report.name,
                "role": report.role,
                "center_ratio": report.center_ratio,
                "dialogue_center_ratio": report.dialogue_center_ratio,
                "coefficients": report.coefficients,
                "findings": [
                    {
                        "code": finding.code,
                        "severity": finding.severity,
                        "message": finding.message,
                        "adjustables": finding.adjustables,
                    }
                    for finding in report.findings
                ],
            }
            for report in result.subbuses
        ],
        "manual_adjustables": result.manual_adjustables,
    }


def render_json(result):
    return json.dumps(result_to_dict(result), ensure_ascii=False, indent=2)


def _fmt_db(value):
    return "-inf" if value is None else f"{value:+.1f}"


def _fmt_phase(value):
    return "-" if value is None else f"{value:.0f}°"


def _fmt_ratio(value):
    return "  n/a " if value is None else f"{value * 100:5.1f}%"


def render_text(result):
    lines = []
    lines.append(f"会话: {result.session or '(未命名)'}  折叠标准: {result.standard.upper()}")
    peak = _fmt_db(result.master_peak_dbfs)
    verdict = "达标" if result.peak_pass else "超标"
    lines.append(
        f"主输出峰值(最坏相干和): {peak} dBFS / 上限 "
        f"{result.peak_ceiling_dbfs:+.1f} dBFS -> {verdict}"
    )
    lines.append("注意: 峰值表只看电平, 声像偏移必须看下面的中心占比与相位检查。")
    lines.append("")
    header = (
        f"{'subbus':<8}{'role':<10}{'中心占比':>8}{'对白中心':>9}  "
        f"{'C→L/R dB':>14}  {'Ls→L dB':>14}  {'Rs→R dB':>14}"
    )
    lines.append(header)
    lines.append("-" * len(header))
    for report in result.subbuses:
        coef = report.coefficients
        c_leg = f"{_fmt_db(coef['C']['to_L_db'])}/{_fmt_db(coef['C']['to_R_db'])}"
        ls_leg = (
            f"{_fmt_db(coef['Ls']['to_L_db'])}"
            f"@{_fmt_phase(coef['Ls']['phase_L_deg'])}"
        )
        rs_leg = (
            f"{_fmt_db(coef['Rs']['to_R_db'])}"
            f"@{_fmt_phase(coef['Rs']['phase_R_deg'])}"
        )
        lines.append(
            f"{report.name:<8}{report.role:<10}"
            f"{_fmt_ratio(report.center_ratio):>8}"
            f"{_fmt_ratio(report.dialogue_center_ratio):>9}  "
            f"{c_leg:>14}  {ls_leg:>14}  {rs_leg:>14}"
        )
    lines.append("")
    if not result.findings:
        lines.append("未发现问题。")
    else:
        lines.append("发现:")
        for report in result.subbuses:
            for finding in report.findings:
                label = SEVERITY_LABEL[finding.severity]
                lines.append(
                    f"  [{label}] {report.name} {finding.code}: {finding.message}"
                )
                for item in finding.adjustables:
                    lines.append(f"      可调: {item}")
    lines.append("")
    lines.append("人工可调项汇总:")
    if result.manual_adjustables:
        for item in result.manual_adjustables:
            lines.append(f"  - {item}")
    else:
        lines.append("  (无)")
    return "\n".join(lines)
