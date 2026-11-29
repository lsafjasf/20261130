# 导演批注时间线重锚定（reanchor）

剪辑挪动、重排、拆分或删除场景后，绑定在旧时间线帧号上的导演批注会落到错误
镜头。本工具用三类证据把批注重新定位到新时间线，并在证据冲突时返回候选列表而
非静默吸附，导出报告始终保留原始批注以便回查。

## 证据模型与权重

每个候选镜头按以下信号累加评分（满分 1.0）：

| 信号 | 权重 | 说明 |
| --- | --- | --- |
| `source_exact` | 0.55 | 批注的源时间码落在镜头的源时间范围 `[source_in, source_out)` 内。主信号：镜头挪动不改变源时间码。 |
| `content_exact` / `content_perceptual` | 0.25 / 0.175 | 批注帧的感知哈希（pHash，64 bit）与镜头内容指纹精确一致，或 Hamming 距离不超过阈值（默认 6）。 |
| `clip_id` | 0.10 | 镜头 ID 在新旧版本间保持不变。 |
| `timeline_proximity` | 0.10 | 新镜头入点与旧时间线位置的接近程度，仅做弱佐证。 |

源时间范围是主锚点，内容指纹用于佐证与消歧，旧锚点（旧镜头 ID、旧帧号、帧哈
希）只做弱信号——这保证「挪动场景」不会被当成内容变化。

## 决策策略（绝不静默吸附）

- `resolved`：唯一源范围命中，且评分不低于 `MinResolveScore`（默认 0.75）。
- `ambiguous`，返回全部带评分和理由的候选：
  - **同源复用**（tie）：同一源素材在新时间线出现多次，最高分差距 ≤ `AmbiguityGap`（默认 0.10）。
  - **内容冲突**（conflict）：源范围命中但帧哈希与镜头指纹不符，候选带 `conflicts` 字段。
  - **跨剪切点**（split）：批注区间的起止落在不同镜头，两侧镜头都标 `is_split` 并映射各自端点。
  - **低置信度**（low_confidence）：最佳候选评分低于解析阈值。
- `unmatched`：新时间线没有任何镜头覆盖原源范围；若内容指纹能匹配到镜头，作为
  `near miss` 候选附在结果里供人工确认，不自动落点。

锚点只含旧镜头 ID / 旧帧号时，引擎用旧时间线把它反推成源时间码（含变速换算），
并在 `trace` 中记录推导过程。

## 可回查性

JSON 报告中每条结果同时包含：

- `original`：输入批注的原始 JSON 字节，逐字保留；
- `annotation`：解析后的结构化批注；
- `placement` / `candidates`：新位置或候选，帧号与 `HH:MM:SS:FF` 时间码并列；
- `trace`：锚点推导与决策链；`warnings`、`signals`、`conflicts` 给出全部依据。

## 输入格式

时间线与批注均为 JSON。所有帧字段既可写整数帧号，也可写 `HH:MM:SS:FF` 时间码
（非丢帧）。

```json
{
  "revision": "cut-v2",
  "fps": 25,
  "clips": [
    {"id": "sc1", "source_id": "src-interview", "track": 0,
     "source_in": 50, "source_out": 250,
     "timeline_in": "00:00:12:00", "timeline_out": "00:00:20:00",
     "speed_pct": 100, "content_hash": "a1b2c3d400000000"}
  ]
}
```

批注锚点字段：`old_clip_id`、`old_timeline_frame`、`source_id`、`source_frame`、
`frame_hash`；可选 `end` 锚点表示区间批注。

## CLI

```bash
go run ./cmd/reanchor \
  -old examples/old_timeline.json \
  -new examples/new_timeline.json \
  -annotations examples/annotations.json \
  -out-json examples/out/report.json \
  -out-text examples/out/report.txt
```

存在 `ambiguous` 或 `unmatched` 时进程以非零码退出，便于在流水线中拦截未处理批
注。`-min-score`、`-hamming` 可覆盖默认阈值。

## 代码结构

- `timecode.go` / `hash.go`：帧-时间码转换、64 位感知哈希与 Hamming 距离。
- `types.go`：镜头、锚点、候选、结果等领域类型与评分权重。
- `engine.go`：锚点源时间反推与候选评分。
- `decide.go`：resolved / ambiguous / unmatched 决策策略。
- `split.go`：跨剪切点检测与两侧端点映射。
- `load.go` / `export.go` / `textreport.go`：输入解析与双格式导出。
- `cmd/reanchor`：命令行入口。
