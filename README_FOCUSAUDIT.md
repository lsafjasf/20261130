# focusaudit

对焦审计工具：把跟焦员的外部拉焦日志和相机逐帧 focus 元数据对齐，
检测滞后、跳档和镜头呼吸补偿错误。无法落到任何帧的拉焦事件不会丢弃，
会带原因保留在报告里。仅依赖 Go 标准库。

## 输入 CSV

三列输入均为带表头的 CSV，支持 `inf`/`infinity` 表示无穷远距离，
空单元格表示该帧缺失对应元数据。

- 拉焦日志（`-pulls`）：`pull_id,time_s,from_distance_m,to_distance_m`，
  `from_distance_m` 可留空。
- 逐帧元数据（`-frames`）：`frame,time_s,focus_mark,focal_length_mm`，
  `focus_mark` 是镜头离散距离档索引，`focal_length_mm` 可留空。
- 镜头标定（`-lens`）：`mark_index,distance_m,label,expected_focal_mm,focal_tolerance_mm`，
  表头前可用 `# default_tolerance_mm=0.3` 设置默认呼吸容差。

## 对齐规则

- 所有拉焦事件和帧按时间排序，每个拉焦点锚定到时间最近的帧。
- 最近帧与事件时间差超过 `-max-gap-s`（默认 0.05s）时标记
  `no_frame_within_gap`；事件时间超出帧时间范围时标记
  `outside_frame_range`，两种情况都保留在 `unmapped_pulls`。
- 已锚定拉焦按锚点划分互不重叠的半开检测窗口
  `[当前锚点, 下一锚点)`，未锚定事件仍按其事件时间截断前一窗口。

## 检测规则

- `lag`（warning）：窗口内首次到达目标档的帧与锚点帧相差超过
  `-max-lag-frames`（默认 2 帧）。
- `skipped_step`（error）：相邻有效帧的档位变化跨过一个或多个标定档。
- `target_not_reached`（error）：窗口结束前镜头从未稳定到目标距离
  对应的离散档。
- `breathing_compensation_error`（error）：某档位连续帧的实测焦距相对
  标定补偿值的偏差超过该档容差，按连续违规段聚合后只报一次。
- `invalid_focus_mark`（error）：帧上的档位索引不在镜头标定表内。

连续目标距离通过最近邻映射到离散档；映射残差记录在
  `quantization_residual_m` 字段，属于正常量化而非异常。

## 用法

```bash
# 生成演示数据
go run ./cmd/gensample -out examples

# 控制台摘要
go run ./cmd/focusaudit \
  -pulls examples/pulls.csv \
  -frames examples/frames.csv \
  -lens examples/lens.csv

# 机器可读 JSON
go run ./cmd/focusaudit \
  -pulls examples/pulls.csv -frames examples/frames.csv -lens examples/lens.csv \
  -json -out report.json

# CI 模式：存在 error 级 finding 时退出码为 3
go run ./cmd/focusaudit -pulls ... -frames ... -lens ... -strict
```

## 代码结构

- `internal/focusio`：CSV 解析与数据模型。
- `internal/lens`：连续距离到离散档的最近邻映射和档位校验。
- `internal/align`：时间锚定、窗口划分和无法落帧原因分类。
- `internal/detect`：滞后、跳档、未到达和呼吸补偿检测。
- `internal/report`：JSON 与文本报告组装。
- `cmd/focusaudit`：审计 CLI；`cmd/gensample`：演示数据生成器。
