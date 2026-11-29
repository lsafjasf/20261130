# Sidechain Audit

针对“背景音乐 sidechain 收到对白预混而不是最终输出，插播出现后没有及时避让”
的可复跑音频控制审计工具。纯 Python 标准库实现，无第三方依赖。

## 根因

旧路由只把 `dialog_premix` 作为 key。对白预混不包含插播、效果声和其他最终节目
内容，因此插播开始时 key 电平没有变化，音乐不会避让。直接把完整 final output
作为唯一 key 又会把被控音乐本身送回检测器，形成反馈；短恢复时间会把音乐中的
4 Hz 起伏放大成可听的泵动。

本实现同时保留两种用途：

- 扫描 bus：`dialog_premix`、`insert_only`、`dialog_plus_insert`、
  `final_output`。其中 `final_output` 含音乐返回，用作复现泵动的对照。
- 生产 bank：独立的 `dialogue`、`insert`、`program_fallback` 三条 key。它们只
  接收最终语音节目（不含被控音乐），逐帧取最大衰减后只作用于音乐返回。

这样插播由 `insert` key 以 3 ms attack 捕获，普通对白由 `dialogue` key 平滑
控制，异常大节目由 `program_fallback` 兜底；音乐不会进入自己的检测回路。

## 控制与审计

每个 key 都有独立的阈值、ratio、attack、hold、release 和最大衰减。静态增益
计算带 4 dB 软拐点，release 以指数曲线恢复。

默认扫描 3 个阈值和 3 个恢复时间：

- 阈值：`-18`、`-24`、`-30 dBFS`
- 恢复：`120`、`350`、`900 ms`

每次控制都记录：

- `key_level_dbfs`：key bus 的 RMS 电平
- `target_gr_db`：静态阈值/ratio 计算出的目标衰减
- `smoothed_gr_db`：经过 attack/hold/release 的实际衰减
- `applied_gain`：最终线性音乐增益
- `hold_active`：恢复保持状态

检测项：

- `insert_not_ducked`：插播音头到 2 dB 衰减超过 120 ms，或起音 200 ms 后的
  覆盖率低于 90%。
- `speech_crushed_over_duck`：关键对白期间平均衰减超过 12 dB，或超过 12 dB
  的帧比例高于 25%。
- `music_pumping`：音乐单独可听区间的控制曲线在 1.5–6 Hz 出现周期分量；
  分数达到 0.45 即判定泵动。
- `speech_under_ducked`：关键对白覆盖率低于 90%。

## 运行

```sh
python3 -m sidechain
python3 -m sidechain --out artifacts/sidechain --strict
python3 -m unittest discover -s tests -v
```

默认生成 20 秒、48 kHz、1 ms 控制帧的确定性节目素材。完整运行约 4 秒。

## 产物

`artifacts/sidechain/`：

- `report.json`：场景、全部扫描结果、推荐单 key、生产 bank 及指标。
- `scan_verdict.csv`：4 bus × 3 阈值 × 3 恢复时间的逐项结论。
- `curves/scan/*.csv.gz`：36 条完整扫描控制曲线。
- `curves/selected/`：推荐单 key、生产 bank 的每条 key、合并曲线，均为明文 CSV。
- `curve_manifest.json`：41 条曲线的路径、行数、列定义和 SHA-256。

默认节目下推荐 `final_output / th-18 / rel120`；生产 bank 的指标为插播延迟
0 ms、插播尾段覆盖 100%、对白平均衰减约 10 dB、泵动分数约 0.05，无缺陷。
`dialog_premix` 在所有扫描点上仍会报 `insert_not_ducked`，与故障现象一致。
