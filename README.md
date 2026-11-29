# vfxpull

面向 VFX 拉片/回批的逐帧清单生成器。输入源帧率、镜头时间范围和分段线性变速曲线，输出：

- 每个时间线帧对应的连续源帧位置、实际覆盖的源帧窗口和映射状态；
- 每个应拉取的源帧及其对应的时间线位置；
- `must_keep` 关键动作帧，以及它们是否能精确落在时间线帧上；
- 任一时间线帧覆盖多个源帧时的 `non_equivalent` 标记和汇总告警。

程序只使用 Go 标准库，不依赖 FFmpeg 或外部脚本。

## 快速开始

```bash
go test ./...
go run ./cmd/vfxpull -input examples/manifest.json
go run ./cmd/vfxpull -input examples/manifest.json -format timeline-csv
go run ./cmd/vfxpull -input examples/manifest.json -format pull-csv -out pull.csv
go run ./cmd/vfxpull -input examples/manifest.json -format keys-csv -out keys.csv
go build -o vfxpull ./cmd/vfxpull
```

`-input -` 从 stdin 读取，`-out -` 或不写 `-out` 输出到 stdout。默认格式为 JSON。

支持的格式：

| 格式 | 用途 |
| --- | --- |
| `json` | 完整报告，包含逐帧结果、源帧拉取清单、关键帧和告警 |
| `timeline-csv` | 每个时间线帧一行，列出源帧窗口和等价性 |
| `pull-csv` | 每个应拉取源帧一行，适合直接生成提取单 |
| `keys-csv` | 仅关键动作源帧及其时间线落点 |

`csv`、`pull`、`keys` 分别是 `timeline-csv`、`pull-csv`、`keys-csv` 的简写。

## 时间与帧号约定

- 时间线帧号和源帧号都是绝对值，镜头区间 `[start_frame, end_frame]` 两端包含。
- 时间线帧率必须大于 0；源镜头从 `source.start_frame` 开始。
- `source.frame_count` 可省略；填写后会校验映射范围没有越界。
- 变速曲线控制点的 `frame` 是绝对时间线帧，可为小数；帧间按线性速度插值，范围外保持首/尾速度。
- `speed = 1` 表示实时播放。源 120 fps 在 24 fps 时间线上实时播放时，每个时间线帧覆盖约 5 个源帧。
- `speed = 0.2` 表示五倍慢放。此时 120 fps 源在 24 fps 时间线上每个时间线帧正好覆盖 1 个源帧。
- `must_keep` 可三选一填写：`source_frame`（绝对源帧）、`source_frame_offset`（相对源起始帧）、`source_seconds`（相对源起始时间）。

核心映射：

```text
p(u) = source_start + (source_fps / timeline_fps) * integral(v(u), timeline_start..u)
```

`v(u)` 是分段线性速度曲线，`p(u)` 是时间线帧 `u` 对应的连续源帧位置。时间线帧 `u` 的实际源帧窗口为：

```text
[floor(p(u)), ceil(p(u + 1)) - 1]
```

窗口内超过 1 个源帧时，单次时间线帧率取样无法保留窗口内全部动作，该行标记为 `non_equivalent`。源帧拉取清单会列出窗口覆盖到的每个源帧，而不是只保留采样点。

关键源帧有三种状态：

- `exact`：源帧起点正好落在整数时间线帧；
- `sampled_mid_frame`：没有落在边界，但某个时间线采样确实取到了该源帧，`equivalent=true`；
- `not_sampled`：所有时间线采样都跳过了该源帧，`equivalent=false`，这是必须拦截的丢失风险。

三种状态都会出现在 `pull_frames` 中；`must_keep=true` 表示该源帧有动作/叙事标记，必须按源帧率保留。

## 输入示例

```json
{
  "timeline_fps": 24,
  "shots": [
    {
      "id": "SH030_120P",
      "source": {
        "file": "plates/SH030_120P.mov",
        "fps": 120,
        "start_frame": 3001,
        "frame_count": 216
      },
      "timeline": { "start_frame": 3001, "end_frame": 3072 },
      "speed_curve": [
        { "frame": 3001, "speed": 0.2 },
        { "frame": 3025, "speed": 0.2 },
        { "frame": 3049, "speed": 1.0 },
        { "frame": 3073, "speed": 1.0 }
      ],
      "must_keep": [
        { "source_frame": 3030, "label": "glass fracture" },
        { "source_frame": 3097, "label": "ramp landing" }
      ]
    }
  ]
}
```

完整三镜头样例见 `examples/manifest.json`，生成结果见 `examples/generated/`。

## 输出判读

`timeline-csv` 的关键列：

- `source_position`：连续源帧位置，可能带小数，绝不要先四舍五入再判断动作；
- `playback_speed`：该时间线位置的实时播放倍率；
- `source_window_start/end/frames`：该时间线帧实际覆盖的源帧范围；
- `mapping`：`exact` 或 `non_equivalent`；
- `equivalent=false`：必须按源帧率拉取，不能只按时间线帧率取样；
- `must_keep_frames`：该时间线窗口内的关键源帧。

`pull-csv` 的关键列：

- `source_frame`：应拉取的绝对源帧；
- `timeline_position`：该源帧对应的精确时间线位置；
- `mapping=exact`：源帧起点正好落在整数时间线帧；
- `mapping=sampled`：时间线采样落入该源帧显示区间，取到的是这个源帧；
- `mapping=non_equivalent`：没有任何时间线采样取到该源帧，必须显式拉取，不能靠时间线帧率重新取样；
- `must_keep=true`：有动作/叙事标记、必须保留的源帧。

JSON 中的 `summary` 给出等价/不等价数量、源帧总数和关键帧风险数量；`warnings` 中的 `SOURCE_WINDOW_COLLAPSE`、`KEY_ACTION_MID_FRAME` 与 `KEY_ACTION_NOT_ON_TIMELINE` 可直接用于回批前拦截。

## 测试

```bash
go test ./...
go vet ./...
```

测试覆盖实时 24→24、实时 120→24、五倍慢放 120→24、线性速度积分、变速镜头的关键帧反解和无效输入。
