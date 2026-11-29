# vfxconform

面向 VFX 回套的“压平损失”审计工具。回套把一个多效果镜头烘成单层后，
画面可能逐帧一致，但原时间线上的蒙版、稳定器和效果参数已经从可编辑层栈里
消失。`vfxconform` 按时间顺序比较每个阶段的**层栈、输入源和渲染结果**，
定位最早的不可逆合并点，并给出保留或重做路径。

仓库没有真实片材；`examples/shot-flattened.json` 是可运行的合成夹具，用于
验证工具。真实镜头需要按下面的清单格式录入各阶段快照，工具不会凭空猜出
实际蒙版形状或跟踪数据。

## 判定规则

1. **记录身份**：蒙版、稳定器、效果按 `层 ID + 记录 ID` 识别，参数内容用
   SHA-256 摘要比较。记录从某阶段消失，才算丢失；同一 ID 参数被改写记为
   `modified`，不直接算丢失，但会在报告里列出。
2. **合并检测**：后一阶段层数下降，或某个新增/存续层通过
   `flattened_from` / `merged_from` 吃掉至少两个前一阶段层，判为合并。
   仅仅携带历史 `flattened_from` 标记、没有新层被吃掉的后续导出，不再重复
   计为合并。
3. **参数丢失**：前一阶段存在的蒙版、稳定器、效果在后续阶段找不到同 ID、
   同摘要的记录，判为丢失。记录被移动到另一层但摘要不变，视为保留。
4. **可恢复性**：以下任一来源能找回丢失记录，才算可恢复：
   - 前一阶段 `preserved.project` 为真；
   - 指向该阶段的工程快照/自动保存；
   - `captures` 明确覆盖该类参数的侧车；
   - 归档内联 `layers` 中存在同 ID、同摘要的记录；
   - 后续阶段重新出现了同 ID、同摘要的记录。
5. **不可逆**：参数丢失且没有任何上述恢复来源。最早一个同时满足“发生合并”
   和“存在不可恢复参数丢失”的转场，就是 `earliest_irreversible_merge`。
6. **输入源切换**：多源被替换成 `pre_render` / `flattened_render` 会单独标记。
   只要原始源文件仍登记了路径或哈希，换源本身不算不可逆；它进入重做路径，
   但不能替代丢失的蒙版/跟踪参数。
7. **渲染比较**：优先比较渲染 SHA-256，其次比较逐帧哈希。也可在渲染记录里
   声明 `compared_to`、`mae`、`changed_fraction` 和
   `verdict: "visually_equivalent"`，由工具按阈值判断。
8. **静默丢失**：发生合并、参数丢失，但渲染指纹一致。这类问题不能靠看成片
   发现，必须看层栈和参数记录。

## 清单格式

阶段数组按从旧到新排列。每个阶段是一次快照，不是假设；工具只比较清单里
实际记录的内容。

```json
{
  "version": 1,
  "shot": {"id": "SH010", "start_frame": 1001, "end_frame": 1120, "frame_rate": "24"},
  "sources": [
    {"id": "plate_a", "path": "plates/A001C003.mxf", "kind": "camera_original", "sha256": "..."},
    {"id": "flat_v012", "path": "renders/flat_v012.mov", "kind": "flattened_render", "sha256": "...", "derived_from": ["plate_a"]}
  ],
  "stages": [
    {
      "id": "precomp",
      "operation": "precomp",
      "layers": [
        {
          "id": "hero",
          "source": "plate_a",
          "in_frame": 1001,
          "out_frame": 1120,
          "masks": [{"id": "roto_hero", "kind": "bezier", "points": [[0.2, 0.15], [0.6, 0.8]]}],
          "stabilizer": {"enabled": true, "method": "tracker_2d", "tracking_data_sha256": "..."},
          "effects": [{"id": "key_hero", "type": "keylight", "params": {"screen": "green"}}]
        }
      ],
      "render": {"sha256": "..."},
      "preserved": {"project": true, "path": "autosave/precomp_v012.nk", "sha256": "..."}
    },
    {
      "id": "flatten",
      "operation": "flatten",
      "layers": [
        {"id": "flat", "source": "flat_v012", "flattened_from": ["bg", "hero", "sky", "grain"]}
      ],
      "render": {"sha256": "..."}
    }
  ],
  "archives": [
    {"id": "hero_roto_v006", "kind": "roto_export", "stage": "precomp", "path": "sidecars/hero_roto_v006.json"}
  ]
}
```

关键字段：

| 字段 | 含义 |
| --- | --- |
| `shot` | 镜头 ID、时间线帧范围、帧率、分辨率 |
| `sources` | 输入源清单；`kind` 用于识别 `pre_render`、`flattened_render` 等中间源 |
| `stages[].layers` | 该阶段完整层栈；蒙版、稳定器、效果都放在所属层内 |
| `stages[].render` | 该阶段渲染指纹；支持 `sha256`、`frame_hashes`、`compared_to`、`mae`、`changed_fraction` |
| `stages[].preserved` | 该阶段的工程快照是否仍可打开 |
| `archives[].captures` | 侧车覆盖范围：`layers`、`masks`、`stabilizer`、`effects`、`sources` |
| `archives[].layers` | 内联记录；按同 ID、同摘要精确恢复 |

`captures: ["layers"]` 表示该归档包含完整层树（含蒙版、稳定器和效果），
不是只含层名。蒙版/效果 ID 应跨阶段保持稳定；缺失 ID 会退化为位置身份并
产生告警，跨层移动时可能误判。

## 运行

```bash
go test ./...
go run ./cmd/vfxconform -input examples/shot-flattened.json -format text
go run ./cmd/vfxconform -input examples/shot-flattened.json -out report.json
go build -o vfxconform ./cmd/vfxconform
```

- `-input -` 从 stdin 读取；`-out -` 或不写 `-out` 输出到 stdout。
- 默认输出 JSON；`-format text` 输出便于人工检查的中文报告。
- `-fail-on-loss` 在发现不可逆合并或不可逆参数丢失时返回退出码 `2`，适合 CI。
- 清单结构错误返回 `3`，I/O 或 JSON 解析错误返回 `1`。

合成夹具的结论：

```text
阶段 5 | 转场 4 | 合并 1 | 参数丢失事件 1
结论: 在 precomp -> flatten 发生首个不可逆合并：4 层压成 1 层，
4 个蒙版、1 个稳定器、5 个效果参数丢失，其中 7 个参数不可恢复。
警告: 合并前后渲染指纹一致，属于静默丢失，不能只看画面是否通过。
```

`original -> precomp` 只是 Hero 换成 `pre_render`，蒙版和稳定器仍在，所以
只判为换源；`precomp -> flatten` 才是真正的不可逆合并点。之后
`flatten -> export`、`export -> reimport` 虽然容器哈希变化，但逐帧哈希一致，
不再重复计为合并。

## 保留与重做

报告同时给出两条路径，二者独立：

- **保留路径**：回到合并前阶段、打开工程快照、从侧车恢复能恢复的参数、
  冻结压平渲染作为画面对照、关闭 Flatten/Consolidate/Bake、重链原始源。
  `available` 表示至少有一个恢复来源；`complete` 表示所有丢失参数都能找回。
- **重做路径**：按合并前镜头范围新建合成、按路径和 SHA-256 重链原始源、
  先恢复可用侧车、再重做缺失的 roto、跟踪和效果，最后用逐帧哈希/`mae`
  对照压平渲染。`complete` 表示所需源文件都已登记；不代表全自动，也不代表
  参数一定等价。

如果两项都不可执行，报告会明确说明缺的是工程快照、侧车还是原始源文件。

## 限制

- 工具只读元数据和哈希，不解码视频、不重建像素。需要像素级判断时，请在
  清单中提供逐帧哈希，或用外部工具测出 `mae` / `changed_fraction` 后写入。
- 渲染一致不能证明蒙版形状或跟踪参数等价；它只说明这次压平没有改变画面。
- 阶段快照必须来自真实版本历史/自动保存/侧车。只有当前压平工程、没有历史
  快照时，工具会正确判为不可逆，但无法替用户找回原始 roto。
- 真实镜头接入时，先导出 `import -> precomp -> flatten -> export -> reimport`
  各阶段的层栈和渲染指纹，再补 `preserved` 与 `archives`；否则报告只能证明
  当前清单里记录了什么。
