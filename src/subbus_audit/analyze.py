"""Fold-down audit: coefficients, phase, center ratio, routing, peak."""

import cmath
import math
from dataclasses import dataclass, field

from .models import CHANNELS, SURROUND_CHANNELS, db_to_linear, linear_to_db
from .standards import (
    GAIN_ERROR_DB,
    GAIN_WARN_DB,
    PHASE_WARN_DEG,
    SILENT,
    reference_matrix,
    wrap_phase,
)

CENTER_RATIO_WARN = 0.85
CENTER_RATIO_ERROR = 0.70

SEVERITY_ORDER = {"error": 0, "warning": 1, "info": 2}


@dataclass
class Finding:
    code: str
    severity: str
    subbus: str
    message: str
    adjustables: list = field(default_factory=list)


@dataclass
class SubbusReport:
    name: str
    role: str
    coefficients: dict = field(default_factory=dict)
    center_ratio: float = None
    dialogue_center_ratio: float = None
    findings: list = field(default_factory=list)


@dataclass
class AuditResult:
    session: str
    standard: str
    subbuses: list = field(default_factory=list)
    findings: list = field(default_factory=list)
    master_peak_dbfs: float = None
    peak_ceiling_dbfs: float = -1.0
    manual_adjustables: list = field(default_factory=list)

    @property
    def peak_pass(self):
        if self.master_peak_dbfs is None:
            return None
        return self.master_peak_dbfs <= self.peak_ceiling_dbfs

    @property
    def worst_severity(self):
        if not self.findings:
            return None
        return min(self.findings, key=lambda f: SEVERITY_ORDER[f.severity]).severity


def _coefficient_row(bus, channel):
    leg = bus.leg(channel)
    return {
        "to_L_db": round(linear_to_db(leg.gain_l), 2) if leg.gain_l > 0 else None,
        "to_R_db": round(linear_to_db(leg.gain_r), 2) if leg.gain_r > 0 else None,
        "phase_L_deg": leg.phase_l_deg if leg.gain_l > 0 else None,
        "phase_R_deg": leg.phase_r_deg if leg.gain_r > 0 else None,
    }


def _check_coefficients(bus, ref, report):
    for channel in CHANNELS:
        leg = bus.leg(channel)
        want = ref[channel]
        legs = (
            ("L", leg.gain_l, want.gain_l, leg.phase_l_deg, want.phase_l_deg),
            ("R", leg.gain_r, want.gain_r, leg.phase_r_deg, want.phase_r_deg),
        )
        for side, gain, ref_gain, phase, ref_phase in legs:
            path = f"subbus[{bus.name}].downmix.{channel}.to_{side}"
            phase_path = f"subbus[{bus.name}].downmix.{channel}.phase_{side}_deg"
            if ref_gain < SILENT and gain > SILENT:
                if channel == "LFE":
                    report.findings.append(Finding(
                        "LFE_FOLDED", "warning", bus.name,
                        f"LFE 以 {linear_to_db(gain):.1f} dB 折入立体声 {side}，"
                        "LoRo/LtRt 通常应丢弃 LFE",
                        [path],
                    ))
                elif channel in SURROUND_CHANNELS:
                    report.findings.append(Finding(
                        "SURROUND_SWAP_SUSPECT", "error", bus.name,
                        f"{channel} 串入对侧 {side}（{linear_to_db(gain):.1f} dB），"
                        "疑似 Ls/Rs 接反",
                        [path],
                    ))
                else:
                    report.findings.append(Finding(
                        "CROSS_CHANNEL_LEAK", "error", bus.name,
                        f"{channel} 泄漏到对侧 {side}（{linear_to_db(gain):.1f} dB）",
                        [path],
                    ))
            elif ref_gain >= SILENT:
                if gain < SILENT:
                    report.findings.append(Finding(
                        "FOLD_LEG_MISSING", "error", bus.name,
                        f"{channel}→{side} 折叠支路缺失（应为 "
                        f"{linear_to_db(ref_gain):.1f} dB）",
                        [path],
                    ))
                    continue
                dev = abs(linear_to_db(gain) - linear_to_db(ref_gain))
                if dev > GAIN_WARN_DB:
                    severity = "error" if dev > GAIN_ERROR_DB else "warning"
                    report.findings.append(Finding(
                        "COEFFICIENT_OFF_STANDARD", severity, bus.name,
                        f"{channel}→{side} 折叠系数 {linear_to_db(gain):.1f} dB，"
                        f"偏离标准 {linear_to_db(ref_gain):.1f} dB（差 {dev:.1f} dB）",
                        [path],
                    ))
                dphi = abs(wrap_phase(phase - ref_phase))
                if dphi > PHASE_WARN_DEG:
                    severity = "error" if dphi > 90.0 else "warning"
                    report.findings.append(Finding(
                        "PHASE_OFF_STANDARD", severity, bus.name,
                        f"{channel}→{side} 相位 {phase:.0f}°，"
                        f"标准应为 {ref_phase:.0f}°（偏 {dphi:.0f}°）",
                        [phase_path],
                    ))


def _check_surround_polarity(bus, report):
    ls_leg = bus.leg("Ls")
    rs_leg = bus.leg("Rs")
    if ls_leg.gain_l < SILENT or rs_leg.gain_r < SILENT:
        return
    diff = abs(wrap_phase(ls_leg.phase_l_deg - rs_leg.phase_r_deg))
    if diff > 90.0:
        report.findings.append(Finding(
            "SURROUND_POLARITY_MISMATCH", "error", bus.name,
            f"Ls→L 与 Rs→R 相位差 {diff:.0f}°，两侧环绕互为反相，"
            "折叠后环绕能量抵入 S 侧声道并拉扯声像",
            [
                f"subbus[{bus.name}].downmix.Ls.phase_L_deg",
                f"subbus[{bus.name}].downmix.Rs.phase_R_deg",
            ],
        ))


def _channel_powers(session, bus_name):
    powers = {}
    dialogue_powers = {}
    for stem in session.stems:
        if stem.subbus != bus_name:
            continue
        power = db_to_linear(stem.rms_dbfs) ** 2
        powers[stem.channel] = powers.get(stem.channel, 0.0) + power
        if stem.role == "dialogue":
            key = stem.channel
            dialogue_powers[key] = dialogue_powers.get(key, 0.0) + power
    return powers, dialogue_powers


def _center_ratio(bus, powers):
    """Mid power fraction of the folded stereo, assuming uncorrelated channels."""
    mid = 0.0
    side = 0.0
    for channel, power in powers.items():
        leg = bus.leg(channel)
        gl = leg.gain_l * cmath.exp(1j * math.radians(leg.phase_l_deg))
        gr = leg.gain_r * cmath.exp(1j * math.radians(leg.phase_r_deg))
        mid += abs((gl + gr) / 2.0) ** 2 * power
        side += abs((gl - gr) / 2.0) ** 2 * power
    total = mid + side
    if total <= 0.0:
        return None
    return mid / total


def _check_center_ratio(bus, report):
    if bus.role != "dialogue":
        return
    ratio = report.dialogue_center_ratio
    if ratio is None:
        report.findings.append(Finding(
            "DIALOGUE_BUS_EMPTY", "warning", bus.name,
            "对白子总线上没有任何 dialogue 角色的 stem",
            [],
        ))
        return
    if ratio < CENTER_RATIO_WARN:
        severity = "error" if ratio < CENTER_RATIO_ERROR else "warning"
        report.findings.append(Finding(
            "DIALOGUE_CENTER_RATIO_LOW", severity, bus.name,
            f"对白中心占比 {ratio * 100:.1f}%，低于 {CENTER_RATIO_WARN * 100:.0f}%，"
            "折叠后对白被侧声道拉偏",
            [
                f"subbus[{bus.name}].downmix.Ls.to_L",
                f"subbus[{bus.name}].downmix.Rs.to_R",
                "stem[<对白stem>].channel",
            ],
        ))


def _check_routing(session, report_by_bus):
    for stem in session.stems:
        report = report_by_bus[stem.subbus]
        bus = session.subbus(stem.subbus)
        stem_path = f"stem[{stem.name}].channel"
        if stem.role == "dialogue":
            if stem.channel in SURROUND_CHANNELS:
                report.findings.append(Finding(
                    "DIALOGUE_IN_SURROUND", "error", stem.subbus,
                    f"对白 stem {stem.name} 送进了环绕声道 {stem.channel}，"
                    "应改送 C（或 L/R 立体声对）",
                    [stem_path],
                ))
            elif stem.channel in ("L", "R"):
                report.findings.append(Finding(
                    "DIALOGUE_OFF_CENTER", "warning", stem.subbus,
                    f"对白 stem {stem.name} 硬贴在 {stem.channel}，"
                    "折叠后不在声像中央",
                    [stem_path],
                ))
            elif stem.channel == "LFE":
                report.findings.append(Finding(
                    "DIALOGUE_IN_LFE", "error", stem.subbus,
                    f"对白 stem {stem.name} 送进了 LFE",
                    [stem_path],
                ))
        if bus is not None and bus.role != "other" and stem.role != "other":
            if bus.role != stem.role:
                report.findings.append(Finding(
                    "ROUTE_ROLE_MISMATCH", "warning", stem.subbus,
                    f"{stem.role} 角色的 stem {stem.name} 送进了 "
                    f"{bus.role} 子总线 {bus.name}",
                    [f"stem[{stem.name}].subbus"],
                ))


def _master_peak_dbfs(session):
    """Worst-case coherent-sum peak of the folded stereo master."""
    peak_l = 0.0
    peak_r = 0.0
    for bus in session.subbuses:
        channel_peak = {}
        for stem in session.stems:
            if stem.subbus != bus.name:
                continue
            linear = db_to_linear(stem.peak_dbfs)
            channel_peak[stem.channel] = channel_peak.get(stem.channel, 0.0) + linear
        for channel, peak in channel_peak.items():
            leg = bus.leg(channel)
            peak_l += leg.gain_l * peak
            peak_r += leg.gain_r * peak
    peak = max(peak_l, peak_r)
    if peak <= 0.0:
        return None
    return linear_to_db(peak)


def analyze_session(session):
    ref = reference_matrix(session.standard)
    result = AuditResult(
        session=session.name,
        standard=session.standard,
        peak_ceiling_dbfs=session.peak_ceiling_dbfs,
    )
    report_by_bus = {}
    for bus in session.subbuses:
        report = SubbusReport(name=bus.name, role=bus.role)
        report.coefficients = {ch: _coefficient_row(bus, ch) for ch in CHANNELS}
        powers, dialogue_powers = _channel_powers(session, bus.name)
        report.center_ratio = _center_ratio(bus, powers)
        report.dialogue_center_ratio = _center_ratio(bus, dialogue_powers)
        _check_coefficients(bus, ref, report)
        _check_surround_polarity(bus, report)
        _check_center_ratio(bus, report)
        report_by_bus[bus.name] = report
        result.subbuses.append(report)
    _check_routing(session, report_by_bus)
    for report in result.subbuses:
        report.findings.sort(key=lambda f: SEVERITY_ORDER[f.severity])
        result.findings.extend(report.findings)
    result.master_peak_dbfs = _master_peak_dbfs(session)
    adjustables = []
    for finding in result.findings:
        for item in finding.adjustables:
            if item not in adjustables:
                adjustables.append(item)
    result.manual_adjustables = adjustables
    return result
