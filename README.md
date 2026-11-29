# 实时播放 / 离线 bounce 一致性审计

仅使用 Go 标准库，复现并修正同一工程中“在线播放与离线导出响度、延迟、尾音不同”的问题。

## 运行

```bash
go run ./cmd/audit
go test ./...
```

默认素材为 192 个采样，插件延迟 5 个采样，尾音窗口 320 个采样，实时回调和离线缓冲均为 16 个采样。关键结果：

```text
== timeline ==
source=192 latency=5 tail=320 render=512
source_end=192 latency_end=197 tail_end=512

== legacy bounce ==
realtime samples=512 peak=0.387182 rms=0.069371 first_nonzero=18 last_nonzero=447
legacy   samples=192 peak=0.379997 rms=0.091881 first_nonzero=16 last_nonzero=186
loudness delta=-2.441 dB
first difference=index 16 realtime=0.000000000 bounce=0.041633930 length_only=false
endpoint state realtime={Fed:512 DelayPos:2 EchoPos:6 Envelope:0} legacy={Fed:16 DelayPos:1 EchoPos:5 Envelope:0.05239444755003633} equal=false

== corrected bounce ==
realtime samples=512 peak=0.387182 rms=0.069371 first_nonzero=18 last_nonzero=447
offline  samples=512 peak=0.387182 rms=0.069371 first_nonzero=18 last_nonzero=447
first difference=none
endpoint state realtime={Fed:512 DelayPos:2 EchoPos:6 Envelope:0} offline={Fed:512 DelayPos:2 EchoPos:6 Envelope:0} equal=true
boundary states equal=true exact=true
```

## 状态差异

插件状态由 `Processor.State` 完整表示：

- `Fed`：已输入采样数，用于确认导出边界。
- `DelayPos`：5 采样 look-ahead 延迟环位置。
- `EchoPos`：11 采样反馈回声环位置。
- `Envelope`：压缩器包络，决定响应后的增益和响度。

旧离线路径 `LegacyBounce` 同时存在三个问题：

1. 每个离线 buffer 新建插件，`Envelope`、延迟环和回声环被重置，造成 buffer 边界增益跳变和整体 RMS 不同。
2. 离线导出按插件报告延迟左移，但实时路径的时间轴仍保留 5 个前导静音采样，造成首个非静音位置提前。
3. 导出长度只到 `source_end`，没有把源结束后仍留在延迟环和回声环中的内容送入渲染，造成尾音截断。

默认素材中，首个差异位于采样 16：实时输出仍为 `0`，旧离线输出已有 `0.041633930`。实时和离线旧路径的首个非静音位置分别为 18 和 16，尾音最后非静音位置分别为 447 和 186。

## 修正约束

实时回调和离线缓冲必须共享同一个插件实例，且渲染时间轴必须覆盖全部边界：

```text
source_end  = source_samples
latency_end = source_samples + plugin_latency
tail_end    = source_samples + plugin_tail
render_size = tail_end
```

离线渲染先把源数据复制到长度为 `render_size` 的缓冲，剩余部分保持为零；实时渲染则在源结束后继续发送零采样。两条路径使用完全相同的 `Processor.Process` 状态转移。插件内的 `silenceFloor` 让延迟和反馈回声在尾音窗口内确定性地归零。

## 一致性证明

`audit_test.go` 进行以下验证：

- `TestRealtimeAndOfflineBounceAreBitExact` 对 11 种实时块大小和 11 种离线缓冲大小做 121 组组合，逐采样比较 `math.Float64bits`，并比较最终 `Processor.State`。
- `TestBoundaryStatesMatchAtEverySharedCallback` 在每次 9 采样回调/缓冲边界比较完整状态。
- `TestExportBoundaryContainsLatencyAndTail` 验证前导延迟、首个非静音位置、尾音跨过 `source_end` 且最终归零。
- `TestLegacyBounceExposesFirstSampleDifference` 锁定旧路径确实产生可定位的首个差异，避免测试在没有复现问题时误通过。

每个组合都要求首个差异不存在、长度一致、端点状态一致，因此修正后的在线与离线输出是逐采样按位一致的。

## 文件

- `processor.go`：延迟、包络压缩和反馈回声插件状态机。
- `render.go`：实时、修正离线、旧离线三条渲染路径。
- `compare.go`：按位首个差异、RMS/峰值、端点及边界状态比较。
- `cmd/audit/main.go`：可执行诊断报告。
