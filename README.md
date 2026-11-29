# 20261130

Repository initialized for 20261130.

## gain_ledger — 增益账本

把一条 DAW 增益链拆成四个独立账本，固定顺序：

```
source -> clip_gain -> clip_automation -> channel_fader -> master_trim
```

每个阶段输出逐样本线性增益，总增益 = 四级增益的逐样本乘积
（即 dB 求和），与处理顺序无关。

### 两条渲染路径

- `render_ideal`：把总增益一次性施加，数学参考，顺序无关。
- `render_serial`：按链顺序逐级施加，每级之后按 headroom 硬削波，
  模拟级间余量有限的导出路径。剪辑师降 clip gain、混音师在 fader
  上补偿时，只要某个中间节点先顶到 headroom，顺序不同就会失真。

### 用法

```bash
python3 -m gain_ledger            # 复现降 gain + fader 补偿的场景并审计
python3 -m unittest discover -s tests
```

```python
from gain_ledger import GainLedger, ClipGain, ClipAutomation, ChannelFader, MasterTrim

ledger = GainLedger(
    clip_gain=ClipGain(-6.0),
    clip_automation=ClipAutomation([(0.0, 0.0), (1.0, -3.0)]),
    channel_fader=ChannelFader(+6.0),
    master_trim=MasterTrim(-0.5),
    sample_rate=48000.0,
)
report = ledger.audit(samples)                    # 规范顺序
bad = ledger.audit(samples, order=("channel_fader", "clip_gain",
                                   "clip_automation", "master_trim"))
report.transparent          # 串行路径是否与理想路径逐样本一致
report.stages               # 每级 min/max dB、节点峰值、削波样本数、首个削波点
report.max_abs_diff         # 串行 vs 理想的最大逐样本偏差
```

`audit()` 逐样本核对：总增益逐样本等于四级增益乘积，串行输出与理想
输出逐样本比对，任何中间节点削波都会定位到具体阶段和样本号。
