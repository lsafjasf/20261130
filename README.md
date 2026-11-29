# Parallel Latency Compensation

面向并联效果链的延迟图重建与运行时补偿：把插件延迟报告、脉冲响应（IR）
和自动化时间统一成一组总线对齐的补偿阶段，并在参数切换时以同步交叉淡化
迁移。

## 核心规则

- `declared_samples=0` 是合法的显式零延迟；字段缺失是 `None`，绝不会被当作零。
- 缺失插件声明时，用 IR 首达阈值测量值补齐。
- 声明和 IR 都有但不一致时，取两者最大值并保留 `disagreement_samples`，避免欠补偿。
- 两者都不可用时抛出 `MissingLatencyError`，错误中包含链名和自动化时刻。
- 每个时刻令 `target = max(latency_i)`，每链补偿 `delay_i = target - latency_i`。
- 自动化事件会重建整张补偿图，而不是只改其中一条链。
- 运行时所有链共用一个 smoothstep 交叉淡化进度，旧图和新图各自完整对齐后再混合。
- 迁移期间收到新目标会合并为“最新待处理目标”，待当前淡化结束后再迁移，避免抽头跳变。

## 快速运行

无需第三方依赖，要求 Python 3.10+。

```bash
PYTHONPATH=src python3 -m latency_comp examples/parallel_lookahead.json
PYTHONPATH=src python3 -m latency_comp examples/parallel_lookahead.json --format text
```

JSON 输出包含每阶段的 `target_latency_samples`、各链 `delays`/`latencies`，
以及报告与 IR 的来源和偏差，可用于还原补偿依据。

## 场景字段

```json
{
  "sample_rate": 48000,
  "migration_ms": 20,
  "chains": {
    "dry": {
      "events": [
        {"at_seconds": 0.0, "declared_samples": 0}
      ]
    },
    "fx": {
      "events": [
        {
          "at_seconds": 0.0,
          "lookahead_samples": 64
        },
        {
          "at_seconds": 1.5,
          "impulse_response": "captures/fx-lookahead-128.wav"
        }
      ]
    }
  }
}
```

每条链可在 0 秒后用新事件改变延迟。事件支持：

- `at_seconds`（也接受 `time_seconds`、`at`）
- `declared_samples`、`declared_latency_samples`、`lookahead_samples`
- `declared_latency_ms`（按 `declared_sample_rate` 或项目采样率换算）
- `impulse_response`：采样值数组，或相对场景文件的 WAV 路径
- `ir_sample_rate`：IR 采集采样率；缺省表示与项目采样率一致
- `onset_threshold`：首达阈值，默认峰值的 5%

WAV 加载支持 8/16/24/32-bit PCM、32/64-bit float、单/多声道（自动转单声道），
不依赖 NumPy。

## Python API

```python
from latency_comp import (
    AutomationCompensator,
    LatencyObservation,
    build_compensation_map,
)

comp_map = build_compensation_map(
    48000,
    {
        "dry": [LatencyObservation(0.0, declared_samples=0)],
        "a": [LatencyObservation(0.0, declared_samples=64)],
        "b": [
            LatencyObservation(0.0, declared_samples=192),
            LatencyObservation(2.0, declared_samples=256),
        ],
    },
    transition_seconds=0.02,
)

engine = AutomationCompensator(comp_map)
for frame in frames:
    compensated = engine.process({
        "dry": frame["dry"],
        "a": frame["a"],
        "b": frame["b"],
    })
```

`SmoothCompensator.configure(delays)` 可用于不预建时间线的实时更新；
`configure_latencies(latencies)` 会一次提交所有链的最新已融合延迟并自动计算
`target - latency`。两者都要求完整链集合，以保持总线相位关系。

## 验证

```bash
PYTHONPATH=src python3 -m unittest discover -s tests -v
```

测试覆盖缺失声明、显式零、IR 补测、报告/IR 冲突、自动化重建、总线冲激对齐、
迁移连续性、迁移中重定向以及后期阶段延迟容量。

## 设计边界

- 补偿只能增加延迟，因此总线整体会承受当前链中最大的 lookahead。
- IR 检测返回阈值首达的整样点位置；跨采样率时换算为项目采样率的小数样点，
  运行时用线性分数延迟读取。
- 若自动化事件比一次迁移更密集，引擎会保留最新目标，保证连续和无点击优先于
  瞬时追点；需要硬同步时应把 `migration_ms` 设为零。

