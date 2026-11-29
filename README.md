# timeline-conform

剪辑时间线回套工具。它把**动态安全区、文字边界、每帧仿射变换**作为同一份排版元数据迁移到输出时间线，而不是把标题/字幕压成固定整帧素材后再丢信息。

## 解决的问题

- 安全区可以随镜头漂移逐帧变化。
- 标题、字幕可以有多个文字区域，并且文字区域本身也能做关键帧动画。
- 回套到新分辨率、新帧率时，安全区和变换一起重映射。
- 每一帧都检查文字四边形是否越过安全区或画幅，并按连续帧段报告越界区域。
- 无法用目标渲染器表达的动态效果会直接失败，不会静默降级成扁平渲染。

## 快速开始

```bash
python3 -m timeline_conform examples/drift_shot.json \
  --no-frame-plans \
  --output /tmp/drift-report.json
```

示例故意包含漂移镜头和越界字幕。命令会写出报告并以 `2` 退出：

```bash
python3 -m timeline_conform examples/drift_shot.json --profile flat
```

扁平渲染会被拒绝，以 `3` 退出，并列出动态安全区、动态文字边界和动态变换的具体层。

安装后也可以直接调用：

```bash
python3 -m pip install -e .
timeline-conform examples/drift_shot.json --allow-overflow
```

## 输入坐标约定

- `safe_area`：画幅坐标（输出像素），每个关键帧是一个 `[x, y, width, height]`。
- `text_bounds`：图层局部坐标。一个关键帧可以用 `rect` 表示单个区域，或用 `rects` 表示多行/多区域文字。
- `transform`：图层局部坐标到画幅的仿射变换，围绕 `anchor` 应用缩放、旋转和斜切。
- `frame`：输入时间线帧号，可以带小数；轨道端点保持，段内线性插值。
- 多区域文字的关键帧必须保持相同的区域数量，否则拒绝输入。
- 旋转做数值线性插值。连续多圈请写成展开角度，例如 `350 -> 370`。

```json
{
  "version": 1,
  "fps": 25,
  "width": 1920,
  "height": 1080,
  "clips": [
    {
      "id": "shot-01",
      "start_frame": 0,
      "end_frame": 120,
      "safe_area": {
        "keyframes": [
          {"frame": 0, "rect": [160, 100, 1600, 880]},
          {"frame": 119, "rect": [420, 160, 1080, 760]}
        ]
      },
      "layers": [
        {
          "id": "title-main",
          "kind": "title",
          "text": "The camera keeps moving",
          "start_frame": 10,
          "end_frame": 110,
          "text_bounds": {
            "keyframes": [
              {"frame": 10, "rect": [0, 0, 900, 130]},
              {"frame": 109, "rect": [0, 0, 980, 130]}
            ]
          },
          "transform": {
            "keyframes": [
              {
                "frame": 10,
                "translate": [280, 650],
                "anchor": [0, 0],
                "scale": [1, 1],
                "rotate_deg": 0
              },
              {
                "frame": 109,
                "translate": [700, 660],
                "anchor": [0, 0],
                "scale": [1, 1],
                "rotate_deg": -3
              }
            ]
          },
          "effects": [
            {"kind": "drop_shadow", "dynamic": false}
          ]
        }
      ]
    }
  ]
}
```

`title` 和 `subtitle` 必须提供 `text_bounds`。缺少文字边界意味着无法做越界检测，这类输入会被拒绝，而不是当作整帧素材通过。

## 输出

报告中的 `clips` 保留迁移后的关键帧，`frames` 给出每一输出帧的完整求值结果：

```json
{
  "frame": 73,
  "clips": [
    {
      "id": "shot-01",
      "safe_area": [398.15, 154.96, 1123.7, 770.08],
      "drift": true,
      "layers": [
        {
          "id": "subtitle-en",
          "transform": [1.08, 0.0, 0.0, 1.08, 360.0, 935.0],
          "text_bounds_local": [[0.0, 0.0, 800.0, 60.0]],
          "text_quads": [[[360.0, 935.0], [1224.0, 935.0], [1224.0, 999.8], [360.0, 999.8]]],
          "containment": {
            "safe_area": [{"left": 38.15, "right": 0.0, "top": 0.0, "bottom": 0.0, "max": 38.15, "outside": true}],
            "frame": [{"left": 0.0, "right": 0.0, "top": 0.0, "bottom": 0.0, "max": 0.0, "outside": false}]
          }
        }
      ]
    }
  ]
}
```

`validation.issues` 把连续越界帧合并成区间，并给出最严重帧、四边越界像素和对应的文字四边形。`frame_overflow` 与 `safe_area_overflow` 分开报告。关闭 `frames` 不会关闭检测，只减少报告体积。

## 渲染能力

| profile | 行为 |
| --- | --- |
| `layered` | 默认。保留动态安全区、文字边界、仿射变换和 2D 图层效果。 |
| `flat` | 仅在整条时间线完全静态且效果可烘焙时允许；任何动态安全区、文字边界或变换都会被拒绝。 |
| `procedural` | 额外透传已知的程序化效果，例如 `mesh_warp`、`text_on_path`、`per_glyph_transform`。 |

未知效果在任何 profile 下都会失败。`layered` 遇到需要程序化求值的动态效果也会失败，避免下游把它当成普通仿射图层静默丢弃。

## 退出码

| 退出码 | 含义 |
| --- | --- |
| `0` | 回套成功，且没有越界；使用 `--allow-overflow` 时也返回 `0`。 |
| `1` | 参数、文件或 JSON 错误。 |
| `2` | 报告已写出，但检测到文字越界。 |
| `3` | 输入无效、效果不受支持，或拒绝扁平渲染。 |

## 边界与限制

- 本工具迁移排版和变换元数据，不负责像素合成或视频编解码。
- 越界检测使用变换后的文字四边形与轴对齐安全区做精确四边比较，不依赖包围盒近似。
- `frames` 是逐帧权威结果；`transform_keyframes` 是迁移后的关键帧快照。下游若自行插值矩阵，在旋转/缩放与非线性分辨率缩放叠加时可能与逐帧结果不同。
- 效果只做能力检查与透传，不会执行 `mesh_warp` 等程序化效果。

## 验证

```bash
python3 -m unittest discover -s tests -v
```

测试覆盖动态安全区越界、多文字区域、分辨率重映射、帧率重采样、未知/程序化效果、扁平渲染拒绝，以及 CLI 退出码。
