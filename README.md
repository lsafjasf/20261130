# cdlscope

把调色交付的一组 CDL 按**镜头元数据、参考帧和 CDL 自身作用域**分配到剪辑镜头，避免同一套调色跨 scene、跨 camera source 污染。Go 1.22+，无第三方依赖。

## 严格匹配规则

- `Scope.SourceID` 和 `Shot.SourceID` 都必须存在且完全相等。空 source **不是通配符**。
- 每个 scope 还必须至少包含 `scene`、`shot`、`frames` 之一；只有 source 的 scope 会被拒绝。
- scope 中声明了的 `scene`、`shot`、`cameraId`、`reel` 必须与镜头元数据逐项相等。
- scope 有 `frames` 时，命中条件是：镜头的 `referenceFrame` 落在某个范围内，或镜头自身的 frame range 与 scope range 相交。
- 多个 CDL 同时命中时选择最具体的作用域；如果最高具体度仍并列，返回 `ErrAmbiguousMatch`，不猜测。
- 无匹配、缺 source ID、歧义都进入 `unmatched`，**绝不会回落到全局默认 CDL**。

同一 CDL 可以带多个 `scopes`；一个 scope 也可以覆盖多个帧范围。`Plan` 会为每个镜头记录实际命中的 `cdlId` 和 `scopeIndex`。

## 使用

```bash
go run ./cmd/cdlscope -in examples/manifest.json -out plan.json
```

输入 `-` 表示 stdin，输出 `-` 表示 stdout。命令会把完整计划写入 `-out`；如果存在未分配镜头，仍会写计划，但退出码为非零，方便流水线阻断后续套色。

`examples/manifest.json` 展示了两场、两个 source 的分配方式：

```json
{
  "cdls": [
    {
      "id": "S01_CAM_A_010",
      "slope": [1.02, 1.0, 0.98],
      "offset": [0, 0, 0],
      "power": [1, 1, 1],
      "saturation": 1.0,
      "scopes": [
        {
          "scene": "S01",
          "shot": "010",
          "sourceId": "CAM_A",
          "cameraId": "A",
          "frames": [{"start": 1000, "end": 1050}]
        }
      ]
    }
  ],
  "shots": [
    {
      "id": "clip_001",
      "scene": "S01",
      "shot": "010",
      "sourceId": "CAM_A",
      "cameraId": "A",
      "referenceFrame": 1020,
      "frames": [{"start": 1000, "end": 1100}]
    }
  ]
}
```

如果镜头缺少 `sourceId`，即使存在 scene 相符的 CDL，该镜头也会得到：

```json
{
  "shotId": "clip_001",
  "code": "missing_source_id",
  "reason": "shot is missing source ID: shot \"clip_001\""
}
```

## 库接口

```go
resolver, err := cdlscope.NewResolver(cdls)
if err != nil {
    // scope 缺 source、只有 source、帧范围非法等会在处理镜头前失败
}

assignment, err := resolver.Resolve(shot)
plan := resolver.Plan(shots)
corrected, err := assignment.CDL.Apply(cdlscope.RGB{0.2, 0.4, 0.6})
```

`CDL.Apply` 使用 ASC CDL 公式：clamp 输入，应用 slope/offset/power，再按 Rec.709 luma 做 saturation，最后 clamp 到 `[0,1]`。JSON 中省略的 slope/power/saturation 默认为 identity 值。

## 验证

```bash
go test ./...
go vet ./...
```
