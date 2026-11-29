# shotconform

用于回套（conform）发布的安全校验工具。解决同名镜头只能靠目录和帧范围区分时，
被“镜头名 + 版本”这类弱键错误覆盖的问题。仅使用 Go 标准库。

## 身份规则

每个渲染使用严格四层身份：

1. `shot_name`：去除首尾空白，保留大小写。
2. `source_sha256`：源媒体文件内容的 64 位小写 SHA-256。
3. 帧区间：闭区间 `[start_frame, end_frame]`，起止帧都参与身份。
4. `version`：规范化为小写；`v1`、`V001`、`1`、`version_1` 都等于 `v001`。

只有四层全部相同才视为同一身份。`shot_name + version` 相同、但源哈希或帧区间
不同，会得到不同身份和不同默认目标路径。

同一身份出现两个及以上渲染时，全部渲染都列入 `unmatched`，整批禁止发布。
这样不会因为目录或文件名不同而静默覆盖其中一个。

## 清单

工具读取严格 JSON 清单。除 `schema`、`destination` 外不允许未知字段，避免拼写
错误被忽略。相对路径按清单文件所在目录解析。

```json
{
  "schema": "shotconform/v1",
  "destination": "published",
  "renders": [
    {
      "label": "sh010_plate_a_v1",
      "shot_name": "SH010",
      "version": "v1",
      "start_frame": 1001,
      "end_frame": 1050,
      "source_media": "sources/sh010_plate_a.mov",
      "file": "renders/plate_a/beauty.1001-1050.exr"
    },
    {
      "label": "sh010_plate_b_v1",
      "shot_name": "SH010",
      "version": "v001",
      "start_frame": 2001,
      "end_frame": 2048,
      "source_media": "sources/sh010_plate_b.mov",
      "file": "renders/plate_b/beauty.2001-2048.exr"
    }
  ]
}
```

字段说明：

- `source_media`：源媒体普通文件路径。存在时始终计算 SHA-256。
- `source_sha256`：可选。可在源文件不可访问时直接提供，也可与 `source_media`
  同时提供用于校验。两者不一致时该渲染判为无效。
- `file`：待发布渲染文件，必须是存在的普通文件。
- `destination`：可选显式目标文件。省略时使用安全默认布局；多个不同身份指向
  同一显式目标会被判为冲突。
- `label`：仅用于报告，不参与身份。

## 使用

预检不会写入目标目录：

```bash
go run ./cmd/conform -manifest conform.json
```

输出 JSON 报告，适合 CI 或后续处理：

```bash
go run ./cmd/conform -manifest conform.json -json
```

预检通过后发布：

```bash
go run ./cmd/conform -manifest conform.json -apply
```

覆盖清单中的目标根目录：

```bash
go run ./cmd/conform -manifest conform.json -dest /delivery/review
```

默认目标路径包含全部四层身份，渲染文件名前还带身份短 ID：

```text
<destination>/<shot_name>/<version>/<start-end>/<source_sha256>/<identity_id>_<file>
```

## 防止错误覆盖

- 发布前先全量预检，不唯一、无身份、目标碰撞或已有异内容目标都会阻止整批发布。
- 提供 `source_media` 时同时重算源媒体哈希；预检后源媒体变化则中止，不会发布
  到旧身份路径。
- 目标已存在且内容相同则跳过；内容不同则报错，绝不覆盖。
- 实际写入先在同目录创建临时文件，再用硬链接原子创建目标。目标在竞争中已存在
  时返回 `ErrDestinationExists`，仍不会覆盖。
- 只有 `ok: true` 的报告才能传入 `Apply`。

## 报告

`unmatched` 会列出所有不能唯一对应的渲染，每项包含索引、标签、文件、镜头名、
版本、帧区间、源哈希、身份 ID、状态和具体原因。状态含义：

- `ambiguous`：完整四层身份重复。
- `invalid`：缺少字段、文件不可读、哈希不匹配等。
- `conflict`：目标路径碰撞、已有异内容文件或目标不是普通文件。

`conflicts` 单独给出冲突类型、涉及渲染和路径。退出码：`0` 预检/发布成功，
`1` 存在未唯一匹配或冲突，`2` 参数、清单或 I/O 错误。

## 开发验证

```bash
gofmt -w *.go cmd/conform/*.go
go test ./...
go vet ./...
```

测试覆盖同名同版本不同源/帧区间、重复身份、显式目标碰撞、已有异内容文件保护、
声明哈希不一致和发布前源媒体变化。
