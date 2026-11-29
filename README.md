# slatematch

场记报告（scene/take 编号）、录音文件名（声音部门自己的 scene/take 标签）
和 camera clip（机内 shot 编号）三套编号的对齐工具，纯 Go 标准库实现。

## 三层身份关系

1. **Scene 层**：规范化的场景号（`"03"`、`"2 a"` 统一为 `3`、`2A`），
   并保留 slate/sound/camera 三个来源各自使用的原始标签，便于审计。
2. **Take 层**：场景内的镜头次。场记 take 与录音文件名解析出的 take
   仅按 scene/take 编码关联，区分 regular / pickup。
3. **Shot 层**：相机部门的 shot 编号。一个 shot 可挂多条 clip
   （A/B 机），并通过 clip 上的 scene/take 标签向上关联。

## 对齐规则（关键约束）

- **编号是身份，时间只是佐证**。匹配完全由 scene/take 标签和 shot 编号决定；
  时间戳只做容差校验，超出容差产生 `TIME_MISMATCH` 并降级为 `review`，
  绝不因为“时间更接近”把素材挪到另一条场记上覆盖编码匹配。
- **高置信（high/aligned）**：唯一录音、至少一条相机素材、无任何 issue。
  多机位（多条 clip、同一 shot）仍可高置信。
- 其余结果一律降级为 `review`，并在 issue 中写明原因，包括：
  `TIME_MISMATCH`、`SHOT_TAG_CONFLICT`、`NO_SCENE_TAKE_TAG`、
  `MULTIPLE_SHOT_IDS`、`MISSING_CAMERA` 等。

## 单列的异常清单

- **重复 take（`duplicate_takes`）**：场记中同一 scene/take 出现多行，
  或多个录音文件携带相同 scene/take 标签。重复行合并为一条 alignment，
  所有记录 ID 保留，状态置为 `duplicate`，不丢弃任何素材。
- **补拍（`pickups`）**：备注命中 `pickup`/`PU`/`补拍` 的场记行、
  录音或素材单独成节；补拍 take 在 take 身份层标记为 `pickup`。
- **缺失声音（`missing_sound`）**：有场记行但找不到同 scene/take
  标签的录音文件。
- 另有 `unmatched_sound` / `unmatched_camera`：无法关联到任何场记行的
  孤儿素材（如无标签 clip、wild track）。

## 输入格式

目录下三个 CSV（表头固定，列名大小写不敏感）：

- `slate.csv`：`scene,take,shot,time,notes`
- `sound.csv`：`file,time,duration_sec,notes`
  （scene/take 从文件名解析，如 `SCN2_T01.wav`、`3A-T2_PU.wav`；
  可选的 `scene`/`take` 列若与文件名冲突会直接报错）
- `camera.csv`：`clip,shot,camera,scene,take,time,notes`
  （`scene`/`take` 可空，表示 clip 未打标签）

时间支持 RFC3339 与 `2006-01-02 15:04:05` 等常见格式。

## 用法

```bash
go run ./cmd/slatematch -dir testdata \
  -json out/report.json -text out/report.txt -tol 4m
```

- `-dir`：CSV 所在目录（默认 `testdata`），也可用 `-slate/-sound/-camera` 单独指定
- `-tol`：时间佐证容差（默认 4 分钟），只影响告警，不影响编号匹配
- 不给 `-json/-text` 时直接把可读报告打印到标准输出

## 测试

```bash
go test ./...
```

`testdata/` 内置一个完整样例，刻意覆盖：时间陷阱（录音时间贴近另一条
场记但标签不符）、场记与录音双重重复 take、补拍、缺失声音、无标签/无
场记的孤儿素材、同 take 双机位。
