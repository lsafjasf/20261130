# cleanplate

VFX 镜头回套前的 textless 底板审计工具，只用 Go 标准库。它把回套镜头
ID、首尾帧号、首尾静帧和交付来源放在同一份清单里核对，输出必须重出
底板的镜头。

本仓库没有真实片材，因此不能凭空给出实际镜头名单；`examples/` 是可运行
的合成夹具，仅用于验证工具。真实名单由下面的 `-list` 从项目 manifest
生成。

## 判定规则

一个镜头只有同时通过以下检查，才算已有可回套的 textless：

1. **镜头 ID 一致**：`id == conform_id`，且候选交付的 `shot_id` 与之一致。
2. **首尾帧一致**：候选的 `head_frame`、`tail_frame` 必须精确等于清单值；
   首尾静帧都必须存在且可解码。
3. **来源干净**：`kind` 必须是 `textless`，`provenance` 只能是
   `camera_original` 或 `vfx_clean_render`。来源未知、烧录源或重绘源均不通过。
4. **没有冒充**：任何 `operation`（除空值和 `none`）或非空 `derived_from`
   都拒绝。模糊、擦除、修补、克隆、inpaint、去台标等结果都不是 textless。
5. **没有烧录标记**：`overlays.subtitles`、`logo`、`other` 任一为真即拒绝。
6. **画面同镜同帧**：将候选首尾帧与参考帧逐像素比较。默认任一帧
   `MAE > 0.06` 或变化像素超过 `20%` 即判为错帧。
7. **不是烧录版副本**：候选首尾文件的 SHA-256 若与任一烧录交付的首尾
   文件完全相同，拒绝。

任一 textless 候选通过即 `textless_ok`。否则镜头为 `remake_required`，
原因包含 `missing_textless`、`retouched_source`、`frame mismatch`、
`duplicate_of_burned_source` 等。

### 关于“擦除干净了”

像素上看起来没有字幕，不等于素材来源是 textless。擦除/修补声明会被直接
拒绝；来源未知也不会被猜成干净版。若要证明“清白”，交付记录必须能追溯到
独立于烧录版的干净源。工具只接受明确来源，并用首尾帧差异防止错帧或直接
复用烧录版。

## Manifest

帧图为 PNG/JPEG/GIF 静帧；相对路径以 manifest 所在目录为基准。帧号是源
帧号，不是秒。

```json
{
  "frame_rate": "24",
  "shots": [
    {
      "id": "SH010",
      "conform_id": "SH010",
      "head_frame": 1001,
      "tail_frame": 1048,
      "reference": {
        "head": "frames/SH010_ref_head.png",
        "tail": "frames/SH010_ref_tail.png"
      },
      "overlay_regions": [
        {"name": "subtitle", "x": 30, "y": 68, "width": 100, "height": 16},
        {"name": "logo", "x": 130, "y": 3, "width": 28, "height": 16}
      ],
      "deliveries": [
        {
          "name": "burn_v1",
          "shot_id": "SH010",
          "kind": "burned_in",
          "provenance": "burned_source",
          "head_frame": 1001,
          "tail_frame": 1048,
          "frames": {
            "head": "frames/SH010_burn_head.png",
            "tail": "frames/SH010_burn_tail.png"
          },
          "overlays": {"subtitles": true, "logo": true}
        },
        {
          "name": "clean_v2",
          "shot_id": "SH010",
          "kind": "textless",
          "provenance": "camera_original",
          "head_frame": 1001,
          "tail_frame": 1048,
          "frames": {
            "head": "frames/SH010_clean_head.png",
            "tail": "frames/SH010_clean_tail.png"
          }
        }
      ]
    }
  ]
}
```

- `reference` 可省略；此时只允许用同镜头、同首尾帧号的 `burned_in` 交付
  作为画面参考。参考只用于对齐和错帧检查，不会把烧录版变成干净版。
- `overlay_regions` 只生成字幕/台标区域差异统计，不参与“是否干净”的
  证明。
- `operation`、`derived_from` 只要存在就拒绝。`operation: "none"` 可省略。
- `provenance` 允许值：`camera_original`、`vfx_clean_render`；
  `burned_source`、`retouched_burned_source`、`unknown` 都会被拒绝。

## 使用

```sh
# 生成合成示例（不是真实片材）
go run ./examples/generate

# 文本报告；有镜头必须重出时退出码为 1
go run ./cmd/cleanplate -manifest examples/manifest.json

# 只输出必须重出的镜头 ID，便于交给制片/后期排期
go run ./cmd/cleanplate -manifest examples/manifest.json -list

# 完整机器可读报告
go run ./cmd/cleanplate -manifest examples/manifest.json -format json

go test ./...
```

可用 `-root` 覆盖相对帧图根目录。画面阈值可用 `-max-mae`、
`-max-changed`、`-pixel-threshold` 调整。退出码：`0` 全部有可用底板，
`1` 至少一个镜头必须重出，`2` 参数/清单/输入错误。

合成示例输出：

```text
TEXTLESS 底板审计  镜头 3  可回套 1  必须重出 2
必须重出底板:
  SH010: missing_textless, only_burned_sources, burned_in_version, ...
  SH030: burned_in_version, retouched_source, ...
```

## 边界

- Go 标准库不解码 MOV/MXF/EXR；本工具处理剪辑/调色系统已抽出的首尾
  PNG/JPEG 静帧，不伪造视频解码能力。
- 图像差异只能发现错帧、尺寸不符和烧录版直接复用。若有人谎报来源，把
  擦除结果标成 `camera_original`，单凭首尾像素无法数学证明它曾被改过；
  因此清单中的来源和 `operation`/`derived_from` 是审计链的一部分，不能
  省略或作假。
