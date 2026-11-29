# clipstitch

用 Go 标准库重建跨 CFexpress 卡的连续素材。程序把每个 clip 的序号、
timecode、有效帧数、首尾码流 SHA-256 与源文件字节范围组合成一份可审计
的重建计划；可选用 `-write` 按范围实际拼接。

## 判定规则

1. 按 `sequence` 排序，并用 `start_timecode` 展开跨午夜的时间轴。若序号与
   timecode 顺序冲突，直接报错，不会静默重排。
2. 上一 clip 的时间轴终点由 `start_timecode + valid_frames` 得到。下一 clip
   起点早于该终点时，视为可能存在真实重叠。
3. 只有同时满足以下条件才裁掉重叠：重叠帧数大于 0；上一段 `tail` 与下一段
   `head` 的帧数都恰好等于重叠帧数；两者 timecode 恰好落在重叠区间；两个
   SHA-256 完全一致。此时输出 `kind: "true_overlap"`。
4. 相邻 timecode 不重叠，但首尾单帧探针哈希相同，判定为相机重复帧
   (`camera_duplicate_frame`)，只裁掉下一段开头那一帧。
5. 上一段标记为 `power_loss` 时不根据 timecode 猜测内容。只保留
   `good_bytes` 之前的字节，并报告丢尾字节、缺失帧和时间轴 gap。若同一交界
   又有哈希验证成功的重叠，则仍裁重叠，同时保留 `power_loss: true`。
6. timecode 表明有重叠但缺少任一侧探针或哈希不同，程序拒绝裁剪。宁可报错，
   不用“大约两秒”去猜 VBR 码流的切点。

依赖“哈希一致 + timecode 一致”是为了避免把静止画面中相同的相机重复帧误判为
整段重叠；反过来，只有 timecode 一致也不足以证明两段字节相同。

## 清单格式

```json
{
  "frame_rate": "60000/1001",
  "clips": [
    {
      "clip": "A001C001",
      "sequence": 1,
      "path": "card-a/A001C001.mxf",
      "size": 2147483648,
      "start_timecode": "10:00:00;00",
      "duration_frames": 3600,
      "valid_frames": 3600,
      "good_bytes": 2147483648,
      "end_state": "clean",
      "head": {
        "timecode": "10:00:00;00",
        "offset": 0,
        "bytes": 2097152,
        "frames": 60,
        "sha256": "..."
      },
      "tail": {
        "timecode": "10:00:58;00",
        "offset": 2145386496,
        "bytes": 2097152,
        "frames": 120,
        "sha256": "..."
      }
    }
  ]
}
```

- `size` 是源 clip 文件总字节数；`good_bytes`、`valid_frames` 可省略，默认等于
  `size`、`duration_frames`。
- `head`/`tail` 可省略，但涉及重叠判定时两侧都必需。
- `head.frames`/`tail.frames` 必须描述探针实际覆盖的帧数；真实重叠时它们必须
  精确等于重叠帧数。尾部探针应覆盖 clip 最后若干帧。
- `sha256` 是探针字节范围的 SHA-256，可写 64 位十六进制或 `sha256:` 前缀。
- `timecode` 支持冒号非 drop-frame 与分号 drop-frame；当前支持 29.97 和 59.94
  的 dropped-frame 计数。
- `end_state` 可选 `clean`、`unknown`、`power_loss`。
- 若 `head.offset != 0` 且需要裁剪该段，程序会报错，因为无法用一个连续范围
  同时保留文件前导头和裁掉重叠部分。

## 使用

```bash
# 只生成重建清单和字节范围
go run ./cmd/clipstitch -manifest clips.json -out plan.json

# 先校验大小与所有首尾 SHA-256，再生成计划
go run ./cmd/clipstitch -manifest clips.json -root /media/cards -check -out plan.json

# 校验并按计划拼接成单个连续码流
go run ./cmd/clipstitch -manifest clips.json -root /media/cards \
  -out plan.json -write recovered.bin
```

`-manifest -` 可从标准输入读取清单，`-out -` 输出到标准输出。`-write` 隐含
源文件校验；默认拒绝覆盖已有输出，可用 `-force` 替换。相对 `path` 由 `-root`
解析。

输出中的 `asset.byte_ranges` 是最终播放顺序的扁平范围，
`new_clips[].byte_ranges` 是按源 clip 分组的同一批范围。每个范围包含：

```json
{
  "source": "card-b/B001.mxf",
  "offset": 2097152,
  "end_exclusive": 2147483648,
  "bytes": 2145386496
}
```

`boundaries` 记录每个交界的 `kind`、重叠/间隔/裁剪帧数、裁剪字节数、
SHA-256 是否验证、`power_loss`、排除的尾字节和缺失帧数。`asset.contiguous`
为 `false` 时，`span_frames` 与 `frames` 不等，表示时间轴仍有 gap（例如断电
丢帧或删掉相邻重复帧后留下的一帧空位）。

## 码流与容器

`-write` 是原样字节拼接，适合 raw elementary stream、已去除容器分隔的片段，
或容器允许直接串接的录像格式。对 MP4/MXF 等带索引和容器头的文件，应使用
输出的字节范围在 remux 工具中抽取有效帧区间，再生成新容器；直接 `cat`
通常不会得到合法文件。本工具不会在 Go 标准库之外解析或伪造容器索引。

## 测试

```bash
go test ./...
```

测试覆盖 29.97 drop-frame、跨午夜、两秒真实重叠、相邻相机重复帧、断电截尾、
哈希不一致拒绝，以及校验后实际拼接的字节结果。
