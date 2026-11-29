#!/usr/bin/env python3
"""automation_fit.py -- 误差有界的自动化控制点精简与验证工具.

场景: DAW 导出的音量(增益)自动化控制点过密, 工程传到旧调音台后被按
控制台控制速率降采样, 保持型(zero-order-hold)重放使音量曲线出现台阶.

本工具:
  1. 生成一条仿真压缩器增益包络的"过密"自动化曲线 (默认 500 Hz);
  2. 用三种插值方式生成误差有界 (L-inf, dB) 的最少控制点:
       - linear : 线性插值, 锥形约束 + DAG 最短路 DP, 可证明最优(点数最少);
       - hold   : 保持型(零阶保持), 单调可达 + DP, 可证明最优;
       - spline : 自然三次样条, 贪心加点(非最优但误差经密网格验证);
  3. 模拟旧调音台降采样(控制速率 + 保持)产生的台阶作为对照基线;
  4. 在压缩后曲线上测量起音(attack)与释放(release)时间并与原曲线对比;
  5. 输出 artifacts/report.json, artifacts/points_<mode>.csv 与
     artifacts/automation_report.svg.

仅使用 Python 标准库.
"""

import argparse
import bisect
import json
import math
import os


# --------------------------------------------------------------------------
# 1. 密集自动化曲线生成: 压缩器增益包络 (dB)
# --------------------------------------------------------------------------

def generate_curve(sr, dur, threshold=-10.0, ratio=4.0,
                   attack_ms=5.0, release_ms=150.0):
    """模拟压缩器增益计算机, 返回 (t[], v[]) — v 为增益 dB (<=0 为主).

    节目素材: 1.0s..2.5s 为响度burst(含 3 Hz 波纹), 其余安静.
    包络 follower: attack/release 单极点平滑, 产生快起音与指数释放.
    """
    n = int(sr * dur) + 1
    t = [i / sr for i in range(n)]
    atk = math.exp(-1.0 / (attack_ms / 1000.0 * sr))
    rel = math.exp(-1.0 / (release_ms / 1000.0 * sr))
    v = []
    gr = 0.0  # 当前增益衰减量 (dB, >=0)
    for ti in t:
        level = -20.0
        if 1.0 <= ti < 2.5:
            level = -2.0 + 0.8 * math.sin(2.0 * math.pi * 3.0 * ti)
        else:
            level += 0.8 * math.sin(2.0 * math.pi * 3.0 * ti)
        target = max(0.0, level - threshold) * (1.0 - 1.0 / ratio)
        coef = atk if target > gr else rel
        gr = coef * gr + (1.0 - coef) * target
        v.append(-gr)
    return t, v


# --------------------------------------------------------------------------
# 2. 由控制点重建密集曲线 (三种插值)
# --------------------------------------------------------------------------

def _cp_lists(cps):
    xs = [p[0] for p in cps]
    ys = [p[1] for p in cps]
    return xs, ys


def sample_linear(cps, tg):
    """线性插值重采样到时间网格 tg."""
    xs, ys = _cp_lists(cps)
    out = []
    for x in tg:
        i = bisect.bisect_right(xs, x)
        if i <= 0:
            out.append(ys[0])
        elif i >= len(xs):
            out.append(ys[-1])
        else:
            f = (x - xs[i - 1]) / (xs[i] - xs[i - 1])
            out.append(ys[i - 1] + f * (ys[i] - ys[i - 1]))
    return out


def sample_hold(cps, tg):
    """零阶保持重采样: 值保持到下一个控制点."""
    xs, ys = _cp_lists(cps)
    out = []
    for x in tg:
        i = bisect.bisect_right(xs, x) - 1
        out.append(ys[max(0, min(i, len(ys) - 1))])
    return out


def _spline_moments(xs, ys):
    """自然三次样条二阶导数 (Thomas 算法解三对角系统)."""
    n = len(xs)
    if n <= 2:
        return [0.0] * n
    h = [xs[i + 1] - xs[i] for i in range(n - 1)]
    # 内点 i=1..n-2:
    # h[i-1]*M[i-1] + 2*(h[i-1]+h[i])*M[i] + h[i]*M[i+1]
    #   = 6*((y[i+1]-y[i])/h[i] - (y[i]-y[i-1])/h[i-1])
    m = n - 2
    a = [0.0] * m  # 下对角
    b = [0.0] * m  # 主对角
    c = [0.0] * m  # 上对角
    d = [0.0] * m  # 右端
    for k in range(m):
        i = k + 1
        a[k] = h[i - 1]
        b[k] = 2.0 * (h[i - 1] + h[i])
        c[k] = h[i]
        d[k] = 6.0 * ((ys[i + 1] - ys[i]) / h[i]
                      - (ys[i] - ys[i - 1]) / h[i - 1])
    # Thomas 前消 (自然边界 M[0]=M[n-1]=0, 端点方程已排除)
    for k in range(1, m):
        w = a[k] / b[k - 1]
        b[k] -= w * c[k - 1]
        d[k] -= w * d[k - 1]
    mi = [0.0] * m
    mi[m - 1] = d[m - 1] / b[m - 1]
    for k in range(m - 2, -1, -1):
        mi[k] = (d[k] - c[k] * mi[k + 1]) / b[k]
    return [0.0] + mi + [0.0]


def sample_spline(cps, tg):
    """自然三次样条重采样."""
    xs, ys = _cp_lists(cps)
    n = len(xs)
    if n == 1:
        return [ys[0]] * len(tg)
    mom = _spline_moments(xs, ys)
    out = []
    for x in tg:
        i = bisect.bisect_right(xs, x) - 1
        i = max(0, min(i, n - 2))
        h = xs[i + 1] - xs[i]
        aa = (xs[i + 1] - x) / h
        bb = (x - xs[i]) / h
        val = (aa * ys[i] + bb * ys[i + 1]
               + ((aa ** 3 - aa) * mom[i]
                  + (bb ** 3 - bb) * mom[i + 1]) * h * h / 6.0)
        out.append(val)
    return out


SAMPLERS = {
    "linear": sample_linear,
    "hold": sample_hold,
    "spline": sample_spline,
}


# --------------------------------------------------------------------------
# 3. 误差有界的最少控制点
# --------------------------------------------------------------------------

def _dp_min_segments(reach):
    """给定每个起点 i 的合法终点集合 (i, r[i]] (reach[i] 为最远合法终点
    的迭代器/列表), 在 DAG 上做最短路 DP, 返回最少段数路径的父指针.
    reach: 列表, reach[i] = 从 i 出发所有合法终点 j 的升序列表.
    """
    n = len(reach)
    inf = float("inf")
    f = [inf] * n
    parent = [-1] * n
    f[0] = 0
    for i in range(n - 1):
        if f[i] == inf:
            continue
        fi1 = f[i] + 1
        for j in reach[i]:
            if fi1 < f[j]:
                f[j] = fi1
                parent[j] = i
    # 回溯
    idx = []
    j = n - 1
    while j >= 0:
        idx.append(j)
        j = parent[j]
    idx.reverse()
    return idx


def simplify_linear_optimal(t, v, tol):
    """线性插值, 顶点取自原曲线, 垂直 L-inf 误差 <= tol 的最少控制点.

    段 (i,j) 合法 <=> 弦斜率 m_j 落在所有中间点的可行斜率锥交集内.
    锥随 j 增大只缩不扩, 一旦变空之后不再可能合法 -> 精确终止.
    对每个 i 扫描全部合法 j 建图, 再 DP 求最少段数 -> 点数可证明最少.
    """
    n = len(t)
    reach = [[] for _ in range(n)]
    for i in range(n - 1):
        ti, vi = t[i], v[i]
        lo = -float("inf")
        hi = float("inf")
        j = i + 1
        while j < n:
            dt = t[j] - ti
            m = (v[j] - vi) / dt
            if lo <= m <= hi:
                reach[i].append(j)
            # 把点 j 的约束并入锥, 供终点 > j 的段使用
            clo = (v[j] - tol - vi) / dt
            chi = (v[j] + tol - vi) / dt
            if clo > lo:
                lo = clo
            if chi < hi:
                hi = chi
            if lo > hi:
                break
            j += 1
    idx = _dp_min_segments(reach)
    return [(t[k], v[k]) for k in idx]


def simplify_hold_optimal(t, v, tol):
    """保持型(零阶保持), 段值 = 段首控制点的值, 误差 <= tol 的最少控制点.

    控制点在其时刻瞬时生效: 段 (i,j) 覆盖样本 i..j-1 (值 v[i]),
    终点 j 由下一个控制点精确命中, 不计入本段误差.
    段合法 <=> 所有 |v[k]-v[i]| <= tol (k in [i, j-1]).
    偏差随 j 单调不减 -> 扫描到首个越界样本即得精确可达集, DP 求最少段数.
    """
    n = len(t)
    reach = [[] for _ in range(n)]
    for i in range(n - 1):
        vi = v[i]
        j = i + 1
        # 样本 j 越界则段 (i,j) 仍合法 (j 是下一段起点), 但 (i,j+1) 不合法
        while j < n and abs(v[j] - vi) <= tol:
            j += 1
        reach[i] = list(range(i + 1, min(j + 1, n)))
    idx = _dp_min_segments(reach)
    # 保持型控制点: 段首取值; 末尾补一个终点锚点
    cps = [(t[k], v[k]) for k in idx]
    return cps


def simplify_spline_greedy(t, v, tol, max_iter=2000):
    """自然三次样条, 贪心加点: 每次把当前误差最大的密点加入节点集,
    直到密网格上的最大误差 <= tol. 非可证明最优, 但误差经全网格验证.
    """
    n = len(t)
    knots = [0, n - 1]
    for _ in range(max_iter):
        cps = [(t[k], v[k]) for k in knots]
        fit = sample_spline(cps, t)
        worst, argworst = -1.0, -1
        for k in range(n):
            e = abs(fit[k] - v[k])
            if e > worst:
                worst, argworst = e, k
        if worst <= tol:
            return cps
        bisect.insort(knots, argworst)
    raise RuntimeError("spline greedy 未在 max_iter 内收敛")


# --------------------------------------------------------------------------
# 4. 起音 / 释放时间测量
# --------------------------------------------------------------------------

def _cross_time(t, v, level, start_idx, direction):
    """从 start_idx 起找 v 首次沿 direction(+1 向下穿越/-1 向上穿越)
    穿过 level 的时刻, 样本间线性插值. 未找到返回 None."""
    n = len(t)
    for k in range(start_idx, n - 1):
        v0, v1 = v[k], v[k + 1]
        if direction > 0 and v0 > level >= v1:
            f = (v0 - level) / (v0 - v1) if v0 != v1 else 0.0
            return t[k] + f * (t[k + 1] - t[k])
        if direction < 0 and v0 < level <= v1:
            f = (level - v0) / (v1 - v0) if v0 != v1 else 0.0
            return t[k] + f * (t[k + 1] - t[k])
    return None


def measure_attack_release(t, v, sr, burst_on=1.0, burst_off=2.5):
    """以 10%..90% 深度穿越法测量起音与释放时间 (秒).

    depth = burst 区间内的最大衰减 (最负值). 起音: burst 开始后
    从 10% 深度到 90% 深度; 释放: burst 结束后从 90% 回到 10%.
    """
    i_on = int(burst_on * sr)
    i_off = int(burst_off * sr)
    depth = min(v[i_on:i_off + 1])
    l10, l90 = 0.1 * depth, 0.9 * depth
    # 起音穿越可能落在 burst 起点前一个采样间隔内, 搜索窗口向前留 50 ms
    a_start = max(0, i_on - int(0.05 * sr))
    a10 = _cross_time(t, v, l10, a_start, +1)
    a90 = _cross_time(t, v, l90, a_start, +1)
    r90 = _cross_time(t, v, l90, i_off, -1)
    r10 = _cross_time(t, v, l10, i_off, -1)
    attack = (a90 - a10) if (a10 is not None and a90 is not None) else None
    release = (r10 - r90) if (r10 is not None and r90 is not None) else None
    return {"depth_db": depth, "attack_s": attack, "release_s": release}


# --------------------------------------------------------------------------
# 5. 旧调音台降采样模拟 (对照基线)
# --------------------------------------------------------------------------

def simulate_console(t, v, console_hz=25.0, max_points=None):
    """旧调音台路径: 按控制台控制速率对密集自动化降采样并保持重放.
    若控制台还有点数上限 max_points, 则先均匀抽稀到该点数再保持.
    返回 (控制点列表, 重建密曲线)."""
    n = len(t)
    sr = (n - 1) / t[-1]
    step = max(1, int(round(sr / console_hz)))
    idx = list(range(0, n, step))
    if idx[-1] != n - 1:
        idx.append(n - 1)
    if max_points and len(idx) > max_points:
        stride = (len(idx) - 1) / (max_points - 1)
        idx = sorted({idx[0], idx[-1]} |
                     {idx[int(round(k * stride))] for k in range(max_points)})
    cps = [(t[k], v[k]) for k in idx]
    recon = sample_hold(cps, t)
    return cps, recon


def max_error(a, b):
    return max(abs(x - y) for x, y in zip(a, b))


# --------------------------------------------------------------------------
# 6. SVG 可视化 (纯标准库手绘)
# --------------------------------------------------------------------------

def _svg_panel(t, dense, recon, cps, y0, y1, x0, ytop, w, h,
               color, title, tol):
    """绘制一个面板: 原曲线(灰) + 重建曲线(彩色) + 控制点."""
    n = len(t)
    t0, t1 = t[0], t[-1]

    def px(ti):
        return x0 + (ti - t0) / (t1 - t0) * w

    def py(vi):
        return ytop + (y1 - vi) / (y1 - y0) * h

    parts = []
    parts.append(
        f'<rect x="{x0}" y="{ytop}" width="{w}" height="{h}" '
        f'fill="#fafafa" stroke="#ccc"/>')
    # 误差带 (围绕原曲线 +-tol 的简化表示: 上下两条浅色线)
    step = max(1, n // 800)
    band_up = " ".join(f"{px(t[k]):.1f},{py(dense[k] + tol):.1f}"
                       for k in range(0, n, step))
    band_lo = " ".join(f"{px(t[k]):.1f},{py(dense[k] - tol):.1f}"
                       for k in range(0, n, step))
    parts.append(f'<polyline points="{band_up}" fill="none" '
                 f'stroke="#cfe8cf" stroke-width="1"/>')
    parts.append(f'<polyline points="{band_lo}" fill="none" '
                 f'stroke="#cfe8cf" stroke-width="1"/>')
    dline = " ".join(f"{px(t[k]):.1f},{py(dense[k]):.1f}"
                     for k in range(0, n, step))
    parts.append(f'<polyline points="{dline}" fill="none" '
                 f'stroke="#999" stroke-width="1.2"/>')
    rline = " ".join(f"{px(t[k]):.1f},{py(recon[k]):.1f}"
                     for k in range(0, n, step))
    parts.append(f'<polyline points="{rline}" fill="none" '
                 f'stroke="{color}" stroke-width="1.6"/>')
    for (ct, cv) in cps:
        parts.append(f'<circle cx="{px(ct):.1f}" cy="{py(cv):.1f}" r="2.6" '
                     f'fill="{color}" stroke="#fff" stroke-width="0.6"/>')
    parts.append(f'<text x="{x0 + 6}" y="{ytop + 14}" font-size="12" '
                 f'fill="#333">{title}</text>')
    return "".join(parts)


def write_svg(path, t, dense, panels, y0, y1, tol):
    """panels: [(title, recon, cps, color), ...]"""
    w, h, gap, x0, ytop0 = 940, 170, 46, 40, 30
    height = ytop0 + len(panels) * (h + gap) + 20
    width = x0 + w + 20
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" width="{width}" '
           f'height="{height}" font-family="monospace">',
           f'<rect width="{width}" height="{height}" fill="white"/>']
    for i, (title, recon, cps, color) in enumerate(panels):
        out.append(_svg_panel(t, dense, recon, cps, y0, y1, x0,
                              ytop0 + i * (h + gap), w, h, color,
                              title, tol))
    out.append("</svg>")
    with open(path, "w", encoding="utf-8") as fh:
        fh.write("".join(out))


# --------------------------------------------------------------------------
# 7. 主流程
# --------------------------------------------------------------------------

def _write_csv(path, cps):
    with open(path, "w", encoding="utf-8") as fh:
        fh.write("time_s,value_db\n")
        for ct, cv in cps:
            fh.write(f"{ct:.6f},{cv:.4f}\n")


def main():
    ap = argparse.ArgumentParser(description="误差有界的自动化控制点精简")
    ap.add_argument("--sr", type=float, default=500.0,
                    help="密集自动化采样率 Hz (默认 500)")
    ap.add_argument("--dur", type=float, default=4.0, help="时长 s")
    ap.add_argument("--tol", type=float, default=0.1,
                    help="L-inf 误差界 dB (默认 0.1)")
    ap.add_argument("--console-hz", type=float, default=25.0,
                    help="旧调音台控制速率 Hz (默认 25)")
    ap.add_argument("--console-max-points", type=int, default=200,
                    help="旧调音台控制点数上限 (默认 200)")
    ap.add_argument("--out", default="artifacts", help="输出目录")
    args = ap.parse_args()

    os.makedirs(args.out, exist_ok=True)
    t, v = generate_curve(args.sr, args.dur)
    n = len(t)
    print(f"[1] 密集自动化: {n} 点 @ {args.sr:.0f} Hz, "
          f"误差界 tol = ±{args.tol} dB")

    ref = measure_attack_release(t, v, args.sr)
    print(f"    原曲线: 深度 {ref['depth_db']:.2f} dB, "
          f"起音 {ref['attack_s']*1000:.1f} ms, "
          f"释放 {ref['release_s']*1000:.1f} ms")

    # 起音/释放验收门限: 指数包络尾部斜率平缓, ±tol 的幅值误差会放大为
    # 穿越时间偏移, 故采用 max(2 ms, 参考值的 5%) 的尺度感知判据.
    atk_gate = max(2.0, 0.05 * ref["attack_s"] * 1000.0)
    rel_gate = max(2.0, 0.05 * ref["release_s"] * 1000.0)

    # -- 三种模式精简 --
    simplifiers = {
        "linear": simplify_linear_optimal(t, v, args.tol),
        "spline": simplify_spline_greedy(t, v, args.tol),
        "hold": simplify_hold_optimal(t, v, args.tol),
    }
    colors = {"linear": "#1f77b4", "spline": "#d62728", "hold": "#2ca02c"}
    report = {"sr": args.sr, "dur": args.dur, "tol_db": args.tol,
              "dense_points": n, "reference": ref, "modes": {}}
    panels = []
    print(f"[2] 精简结果 (tol = ±{args.tol} dB):")
    print(f"    {'mode':<8}{'points':>8}{'max_err_dB':>12}"
          f"{'attack_ms':>11}{'release_ms':>12}"
          f"{'dAtk_ms':>9}{'dRel_ms':>9}  verdict")
    for mode, cps in simplifiers.items():
        recon = SAMPLERS[mode](cps, t)
        err = max_error(recon, v)
        m = measure_attack_release(t, recon, args.sr)
        datk = (m["attack_s"] - ref["attack_s"]) * 1000.0
        drel = (m["release_s"] - ref["release_s"]) * 1000.0
        ok = (err <= args.tol * 1.0001
              and abs(datk) <= atk_gate and abs(drel) <= rel_gate)
        report["modes"][mode] = {
            "points": len(cps), "max_err_db": err,
            "attack_ms": m["attack_s"] * 1000.0,
            "release_ms": m["release_s"] * 1000.0,
            "attack_delta_ms": datk, "release_delta_ms": drel,
            "error_bounded": err <= args.tol * 1.0001,
            "attack_release_ok": (abs(datk) <= atk_gate
                                  and abs(drel) <= rel_gate),
            "attack_gate_ms": atk_gate, "release_gate_ms": rel_gate,
        }
        print(f"    {mode:<8}{len(cps):>8}{err:>12.4f}"
              f"{m['attack_s']*1000:>11.2f}{m['release_s']*1000:>12.2f}"
              f"{datk:>9.2f}{drel:>9.2f}  {'PASS' if ok else 'FAIL'}")
        _write_csv(os.path.join(args.out, f"points_{mode}.csv"), cps)
        panels.append((f"{mode}  ({len(cps)} pts, err {err:.3f} dB)",
                       recon, cps, colors[mode]))

    # -- 旧调音台对照 --
    cps_c, recon_c = simulate_console(t, v, args.console_hz,
                                      args.console_max_points)
    err_c = max_error(recon_c, v)
    m_c = measure_attack_release(t, recon_c, args.sr)
    report["console_naive"] = {
        "points": len(cps_c), "max_err_db": err_c,
        "attack_ms": m_c["attack_s"] * 1000.0,
        "release_ms": m_c["release_s"] * 1000.0,
        "attack_delta_ms": (m_c["attack_s"] - ref["attack_s"]) * 1000.0,
        "release_delta_ms": (m_c["release_s"] - ref["release_s"]) * 1000.0,
    }
    print(f"[3] 旧调音台降采样对照 ({args.console_hz:.0f} Hz 保持, "
          f"上限 {args.console_max_points} 点): "
          f"{len(cps_c)} 点, 台阶误差 {err_c:.3f} dB, "
          f"起音偏差 {report['console_naive']['attack_delta_ms']:+.2f} ms, "
          f"释放偏差 {report['console_naive']['release_delta_ms']:+.2f} ms")
    panels.append((f"console naive hold ({len(cps_c)} pts, "
                   f"err {err_c:.3f} dB)", recon_c, cps_c, "#9467bd"))

    # -- 输出 --
    y0 = min(v) - 0.5
    y1 = max(v) + 0.5
    svg_path = os.path.join(args.out, "automation_report.svg")
    write_svg(svg_path, t, v, panels, y0, y1, args.tol)
    json_path = os.path.join(args.out, "report.json")
    with open(json_path, "w", encoding="utf-8") as fh:
        json.dump(report, fh, ensure_ascii=False, indent=2)
    print(f"[4] 输出: {json_path}, {svg_path}, "
          f"points_linear/spline/hold.csv")


if __name__ == "__main__":
    main()
