# adr-align

根据旧剧本生成的 ADR 清单，对齐到当前画面：逐条比对台词、口型区间和新的
`source_range`，输出 `dub`（仍可配音）、`rewrite`（需要改写）、`delete`
（必须删掉）三态判定及每条依据。只使用 Go 标准库。

## 快速开始

```sh
go run ./cmd/adr-align -project testdata/project.json
go run ./cmd/adr-align -project testdata/project.json -json
go run ./cmd/adr-align -project testdata/project.json -out report.json -json
go test ./...
```

参数：

- `-project`：输入 JSON；也可以把路径作为唯一位置参数。
- `-json`：输出机器可读报告，默认输出中文文本报告。
- `-out`：写入文件，默认写到 stdout。
- `-fps` / `-timecode`：覆盖输入里的帧率和时间码模式（`auto`、`ndf`、`df`）。

## 输入格式

`old.shots` 可选；有完整旧镜头范围时，跨 take 的映射最准确。`old.cues`
和 `current.shots` 必填。所有区间都是半开区间 `[start, end)`。

```json
{
  "title": "Episode 4",
  "fps": "24",
  "timecode": "auto",
  "old": {
    "revision": "script-v1",
    "shots": [
      {
        "id": "S01-01", "scene": "S01", "shot": "01",
        "source_id": "A001",
        "source_range": {"start": "00:00:41:16", "end": "00:00:45:20"}
      }
    ],
    "cues": [
      {
        "id": "ADR-001", "character": "MARA", "shot_id": "S01-01",
        "scene": "S01", "shot": "01", "source_id": "A001",
        "line": "We don't have much time.",
        "source_range": {"start": "00:00:42:02", "end": "00:00:43:18"},
        "lip_range": {"start": "00:00:42:04", "end": "00:00:43:16"}
      }
    ]
  },
  "current": {
    "revision": "picture-lock-v7",
    "shots": [
      {
        "id": "S01-01", "scene": "S01", "shot": "01",
        "source_id": "A001",
        "source_range": {"start": "00:00:41:06", "end": "00:00:46:06"},
        "lines": [
          {
            "id": "L001", "character": "MARA",
            "text": "We don't have much time.",
            "lip_range": {"start": "00:00:42:04", "end": "00:00:43:16"}
          }
        ]
      }
    ]
  }
}
```

时间标记写法：

- 纯整数或 `1000f`：帧号。
- `HH:MM:SS:FF`：非丢帧时间码。
- `HH:MM:SS;FF`：丢帧时间码，仅 29.97 / 59.94。
- `HH:MM:SS.mmm`：按实际秒数换算。

`fps` 可写 JSON 数字或字符串，支持整数、小数或分数，如 `24`、`23.976`、
`24000/1001`。

## 判定规则

### 1. 镜头匹配

依次尝试：`shot_id` / 当前镜头 ID → 场次+镜号 → 同 `source_id` 且
`source_range` 重叠最大 → 同 `source_id` 唯一候选 → 同场次唯一候选。
多个候选同等命中时标记 `ambiguous_shot`，至少判为 `rewrite`，不会静默猜。

### 2. 旧区间映射到新 source range

- 旧、新 `source_id` 相同：按绝对帧号对应。新镜头裁掉 cue 头尾时，用
  `source_range` 求交集；保留比例低于 20% 直接删除，20%–<90% 改写。
- `source_id` 不同或缺失：按旧镜头范围到新镜头范围的相对位置线性映射，
  并计算 `scale`。时长变化超过 10%（`scale_delta`）判为 `rewrite`。
- 旧 `old.shots` 未提供时，只能以 cue 自身范围估算旧镜头范围，并输出
  `old_shot_range_assumed` 提示。

`source_id` 变化本身只说明换了 take，不直接等于删除；最终仍看新画面里的
台词、口型和映射后的区间。

### 3. 台词对齐

先做大小写、标点和空白归一化，再组合字符编辑距离与顺序敏感的 token
序列相似度。默认：

- 相似度 ≥ 92%：台词一致，可继续判断配音。
- 35%–92%：台词改写，`rewrite`。
- < 35%：同角色台词已替换，旧 cue 删除。

数字变化（`number_changed`）和否定词变化（`negation_changed`）始终触发
`rewrite`，即使字符相似度很高。报告给出 token diff 和相似度。

### 4. 口型对齐

把旧 `lip_range` / `lip_ranges` 用同一套映射换到新时间轴，再与当前角色的
口型区间求覆盖：

- 覆盖 ≥ 80%：口型可用。
- 覆盖 < 80%：`rewrite`。
- 旧 cue 没有口型区间：只按台词和 source 判断，报告标记 `no_old_lip`。
- 旧 cue 有口型但当前行没有口型数据：`lip_data_missing`，`rewrite`。
- 旧口型落在旧 cue 区间之外：`old_lip_outside_cue`，`rewrite`。

### 5. 三态判定

删除优先，其次改写，全部通过才保留：

- `delete`：镜头不存在；cue 与新 source range 无交集；保留 < 20%；当前
  镜头有台词数据但该角色台词已移除；同角色台词相似度 < 35%。
- `rewrite`：保留 20%–<90%；头尾裁切超过 2 帧；重定时超过 10%；台词
  35%–92% 或数字/否定变化；口型覆盖 < 80% 或缺口型数据；镜头/台词匹配
  有歧义。
- `dub`：镜头匹配唯一；source 完整覆盖 cue；台词一致；口型覆盖 ≥ 80%；
  无关键语义变化。

阈值可通过输入中的 `options` 覆盖：

```json
{
  "options": {
    "keep_dialogue_similarity": 0.92,
    "related_dialogue_similarity": 0.35,
    "keep_lip_coverage": 0.8,
    "keep_retain_ratio": 0.9,
    "delete_retain_ratio": 0.2,
    "max_scale_delta": 0.1,
    "edge_tolerance_frames": 2
  }
}
```

## 报告内容

文本报告每条 cue 包含：状态、角色、匹配到的当前镜头及匹配方式、旧/新台词、
相似度和差异片段、旧 source、新 source range、对齐区间、保留比例、头尾裁切、
映射方式与 scale、旧/映射后/当前口型、覆盖率，以及逐条 `[code]` 依据。

JSON 报告的每个 cue 带 `status`、`findings`、`source`、`dialogue`、`lip`
和 `suggested_source_range`。常见证据码：

`shot_matched`、`shot_missing`、`ambiguous_shot`、`source_intact`、
`source_trimmed`、`source_mostly_removed`、`source_removed`、
`shot_retimed`、`source_changed`、`dialogue_same`、`dialogue_changed`、
`dialogue_replaced`、`number_changed`、`negation_changed`、
`character_line_missing`、`current_line_data_missing`、`lip_covered`、
`lip_mismatch`、`lip_data_missing`。

## 边界说明

- 台词相似度是启发式匹配，不做语义理解；数字和否定词规则是确定性补充，
  但姓名、指代和同义改写仍建议人工复核。
- 工具处理的是 ADR cue 清单，不判断旧录音素材能否复用；换 take 后仍可能
  以同一句台词重新配音。
- 相对映射依赖旧镜头完整范围；只有 cue 区间时会在报告中明确标注假设。
- 当前只对齐 source range；若工作流需要时间线 range，可在同一模型上增加
  `timeline_range` 后复用现有映射和证据结构。
