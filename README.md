# 多设备音频总线样本对齐

该模块把 `program`、`monitor`、`record` 三条总线统一到同一参考时间线，处理串联音频设备之间不同的采样时钟域。对齐只使用两类输入：

- **设备时钟域**：标称采样率和实测频差 PPM，负责跨设备的样本速率比例。
- **buffer 回传记录**：每个 buffer 首帧在设备域和参考域的位置，负责确定相位锚点。

核心计算全部使用 `math/big.Rat`。buffer 回调不会把“上次修正值”再加回来，因此长时间运行、暂停恢复或换设备都不会形成累计舍入误差。

## 时间线定义

参考域是宿主音频图使用的规范采样时间线。设备 `d` 的实际频率为：

```text
actual_rate = sample_rate * (1 + ppm / 1_000_000)
```

设备帧与参考帧的比例为：

```text
frames_per_reference = device_actual_rate / reference_actual_rate
```

一条 buffer 回传记录 `(device_frame, reference_frame)` 建立相位锚点后，任意参考帧 `r` 对应的设备帧为：

```text
device_frame(r) = anchor_device + (r - anchor_reference) * frames_per_reference
```

反变换使用同一个锚点和同一个有理数比例。每次换算都从锚点重新计算，而不是在上一结果上加减整数帧。

`BufferRecord.DeviceFrame` 和 `BufferRecord.ReferenceFrame` 必须表示 buffer 的同一端点。本模块默认两者都是首帧；如果驱动上报末帧，请在上报前统一转换。

## 状态迁移

`Session` 保证以下不变量：

- **起播**：三路 bus 必须在同一个参考帧锚定；设备帧可以相差任意多个时钟周期。
- **暂停**：只冻结规范 playhead，不把暂停墙钟时间计入节目位置。
- **恢复**：使用恢复时的 buffer 回传记录，在同一 playhead 上重新锚定。暂停期间设备继续空转的帧位置不会污染时间线。
- **换设备**：切换记录的 `reference_frame` 必须等于当前 playhead；新设备关系替换旧关系，不叠加补偿量。

因此，每次状态迁移的逻辑样本位置误差为 0；后续误差只来自设备上报位置的整数量化，并保持在 `1 / (2 * frames_per_reference)` 参考帧以内。

## 代码结构

- `clock.go`：时钟域校验与精确频差比例。
- `relation.go`：设备域与参考域之间的仿射双向映射。
- `alignment.go`：buffer 回传记录分组、锚定、误差和漂移诊断。
- `session.go`：playhead、起播、暂停、恢复和设备切换状态机。
- `scenario.go`：按多个独立时钟域生成回传记录并做端到端验证。
- `cmd/audiobus-align`：JSON 场景验证 CLI。

## 快速验证

```bash
go test ./...
go run ./cmd/audiobus-align -scenario examples/cascaded-clocks.json
```

示例使用 48 kHz 参考时钟和三台分别偏 `+17 ppm`、`-23 ppm`、`+6 ppm` 的设备，运行 5 分钟，中途暂停并让设备空转 1 秒，再把监听设备切到 `-9 ppm` 的新时钟域。输出类似：

```text
PASS program-monitor-record-cascade: records=168757 max_alignment=0.500 frames max_drift=0.013 frames max_seam=0.000 frames
  program program-dac        segment=0 max=0.500 frames rms=0.289 drift=+0.000052 ppm/+0.000249 frames
  monitor monitor-dac        segment=1 max=0.500 frames rms=0.288 drift=+0.000029 ppm/+0.000138 frames
  monitor monitor-dac-b      segment=2 max=0.500 frames rms=0.288 drift=-0.001996 ppm/-0.009580 frames
  transition start  frame=0.000 seam=0.000000 frames
  transition pause  frame=4800000.000 seam=0.000000 frames
  transition resume frame=4800000.000 seam=0.000000 frames
  transition switch frame=9600000.000 bus=monitor device=monitor-dac-b seam=0.000000 frames
```

`max_alignment=0.500` 是设备帧取整造成的理论边界，不随时间增长；`max_drift` 是回传序列的回归趋势，仍远小于一个参考帧；所有状态迁移的 `seam` 都是 0。

CLI 默认输出文本，`-format json` 可得到机器可读的 `ScenarioReport`。验证失败时进程退出码为 1，输入或场景非法时为 2。

## 库调用

```go
alignment, err := audiobus.BuildAlignment(records, audiobus.AlignmentConfig{
    Reference:       reference,
    Devices:         devices,
    BusDevices:      map[audiobus.Bus]string{
        audiobus.ProgramBus: "program-dac",
        audiobus.MonitorBus: "monitor-dac",
        audiobus.RecordBus:  "record-adc",
    },
    ToleranceFrames: 0.51,
})
```

`BuildAlignment` 只用每个 bus 的第一条回传记录确定相位；后续记录仅用于验证。`Reports()` 会给出最大绝对误差、RMS、回归漂移 PPM 和漂移帧数。

播放控制使用 `NewSession`、`Start`、`Pause`、`Resume`、`Switch` 和 `Advance`。`DeviceFrame(bus)` 返回精确有理数位置，物理渲染器应把分数部分送入 SRC 或按累计理想位置规划 buffer，不能每个回调单独四舍五入。

## 场景字段

`examples/cascaded-clocks.json` 展示了完整格式：

- `reference`、`devices`：参考时钟域和设备时钟域。
- `buses`：三条总线到当前设备的映射。
- `initial_device_frames`：起播时各设备落后的时钟周期数。
- `buffer_frames`、`duration_frames`：回调块大小和验证时长。
- `events`：`pause`、`resume`、`switch`；`pause_gap_frames` 表示暂停期间设备继续运行的参考帧数。
- `anchor_device_frame`：换设备时新设备对应的 buffer 首帧。
- `tolerance_frames`：单段允许的最大误差，通常设为略大于 0.5。

场景验证同时检查：

- 每个 bus 每个连续设备片段的最大误差和漂移趋势。
- 起播、暂停、恢复、切换的 seam。
- 暂停后若在另一个规范帧恢复会被拒绝，避免把暂停墙钟时间计入节目时间线。
