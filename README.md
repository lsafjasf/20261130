# 20261130

Repository initialized for 20261130.

## lensaudit

纯 Go 实现的镜头元数据审计工具（不接相机 SDK）。把相机镜头元数据
（焦距、焦点距离、对焦马达位置）与画面切点、外部跟焦日志对照，识别
换镜后被沿用（`carried_over`）或错配（`mismatched`）的参数；无法证明
的保留为 `needs_review`，交人工确认。

### 输入

均为 JSON 数组，时间轴统一为秒：

- `-meta`：镜头元数据采样 `[{"time","focal_length_mm","focus_distance_m","motor_position"}]`
- `-cuts`：画面切点 `[{"time","label"}]`
- `-ff`（可选）：外部跟焦日志 `[{"time","focus_distance_m","source"}]`

### 判定逻辑

- 参数在切点处保持不变：跟焦日志矛盾 → `carried_over`；无日志覆盖 → `needs_review`
- 马达位置与焦距在切点处只有一个跳变：另一个判 `carried_over`
- 段内焦点距离跳变而跟焦日志未同步 → `mismatched`；日志同步则为真实跟焦，不报
- 段内元数据与跟焦日志持续系统性偏差（≥80% 配对点超差）→ `mismatched`
- 焦距/马达段内孤立跳变、无外部证据 → `needs_review`

### 用法

```sh
go run ./cmd/lensaudit -meta examples/meta.json -cuts examples/cuts.json \
    -ff examples/followfocus.json            # 文本报告
go run ./cmd/lensaudit ... -format json      # JSON 报告
go test ./...                                # 单元测试
```

发现 `carried_over`/`mismatched` 时退出码为 1。容差可用
`-focus-tol`、`-focal-tol-mm`、`-align-window`、`-cut-window` 调整。
