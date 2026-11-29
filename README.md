# 20261130

Repository initialized for 20261130.

## takeresolver

同一镜头的多个 take 被新版本替换后，修正音轨/字幕对旧 take 的引用。仅使用 Go 标准库。

### 数据模型

- `Take`：`id`、`shot_id`、`version`、`video_hash`（画面哈希）、`audio_fingerprint`（声音指纹）、可选 `superseded_by`（显式替换链）。
- `Reference`：音轨（`audio`）或字幕（`subtitle`）对 take 的引用。

### 对应规则

- 音轨引用按**声音指纹**对应，字幕引用按**画面哈希**对应。
- 候选须为同镜头、更高版本，且在显式替换链上（若旧 take 声明了 `superseded_by`）。
- 恰好一个候选才替换（`replaced`）；零个候选记断链（`broken`）；多个候选保留原引用并记录候选（`ambiguous`）；已是最新则不变（`kept`）。
- 旧 take 缺失时不报错中断，保留断链记录于报告的 `broken_links`。

### 用法

```sh
go run . -takes testdata/takes.json -refs testdata/refs.json -out report.json
go test ./...
```

报告含 `resolutions`（逐条结果与原因）、`broken_links`（断链记录）、`references`（解析后的引用列表）。
