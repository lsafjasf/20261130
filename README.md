# 20261130

Repository initialized for 20261130.

## automation_fit.py

误差有界的自动化控制点精简与验证工具（纯标准库，Python 3）。

场景：DAW 自动化控制点过密，工程传到旧调音台后被按控制速率降采样，
保持型重放使音量曲线出现台阶。本工具比较 linear / spline / hold 三种
插值，生成 L-inf 误差有界的最少控制点，并验证压缩后的起音与释放时间。

```bash
python3 automation_fit.py                 # 默认 tol=±0.1 dB, 500 Hz 密曲线
python3 automation_fit.py --tol 0.05      # 更严误差界
```

输出（`artifacts/`）：
- `report.json` — 各模式点数 / 实测最大误差 / 起音释放时间及偏差
- `points_linear.csv` `points_spline.csv` `points_hold.csv` — 控制点
- `automation_report.svg` — 原曲线 vs 重建曲线 vs 旧调音台降采样对照

说明：linear 与 hold 为 DAG 最短路 DP，点数可证明最少（顶点取自原曲线）；
spline 为贪心加点，误差经全密网格验证。起音/释放按 10%–90% 深度穿越法
测量，验收门限为 max(2 ms, 参考值的 5%)。
