# DKSync

`dkalign` 是用于下游键（DSK）fill/key 逐场诊断的纯 Go 工具。它把 key
时间戳重新映射到 fill 时间轴，统一裁剪坐标，并在 key alpha 提前释放时保持
最后一个有效 key，同时输出每一场及每一帧的状态。

## 使用

```sh
# 原始视图：保留并标出 HALF_FRAME / EARLY_RELEASE
go run . -mode raw -format text artifacts/run/raw-frames.json

# 对齐视图：半帧校正、crop 归零、短时 key hold
go run . -mode aligned -format json artifacts/run/raw-frames.json

go test ./...
```

可从标准输入读取，也可用 `-out` 写文件：

```sh
go run . -mode aligned -format json -out aligned.json raw.json
```

## 判定

- `HALF_FRAME`：`KeyPTS - FillPTS` 为 `±1`，说明 fill/key 落在相邻场。
- `MISSING_KEY`：对齐后的 fill 时间点在 key 流中没有任何样本。
- `EARLY_RELEASE`：fill 仍有字幕 alpha，但对应 key alpha 已消失。
- `KEY_HELD`：key 提前释放后，继续复用最后一个有效 key；fill 消失时释放。
- `ALPHA_RGB_MISMATCH`：fill 与 key 的前景有无或包围盒不一致。
- `CROP_DRIFT`：源 crop 未对齐；汇总只统计真正有 keyed 输出的场。
- `EDGE_FLICKER`：连续稳定画面中，中间场边缘像素数相对前后场孤立跳变。

`raw` 模式只报告源域缺陷；`aligned` 模式输出修复后的状态。JSON 报告的
字段与 `artifacts/run/*.json` 兼容，顶层可以是报告对象、帧数组或场数组。
