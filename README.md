# cardaudit：三卡两盘扇区级拷贝校验工具

面向“三张存储卡并行拷贝到两个目标盘”场景的内容校验与坏副本隔离工具。
纯 Go 标准库实现（`crypto/sha256`、`encoding/json`、`io`、`os` 等），无第三方依赖。

## 裁决原则

- **只认内容，不认时间**：清单与对账全程不读取、不记录、不比较 mtime/ctime/atime，版本新旧一律由 SHA-256 内容哈希决定。
- **三方清单**：每条记录同时携带卡号、扇区读取长度、媒体内容校验三类信息。
- **目录大小不作裁决依据**：`total_bytes` 仅作汇总展示；同长度字节篡改与边界截断都逐文件识别。
- **坏副本只隔离不删除**：移动到隔离区并保留 `盘/卡号/相对路径` 层级，跨文件系统自动回退为拷贝后删除。

## 三方清单字段

| 维度 | 字段 | 含义 |
| --- | --- | --- |
| 卡号 | `card_id` / `rel_path` | 归属存储卡与卡内相对路径，对账主键 |
| 扇区读取长度 | `sector_size` / `read_count` / `sector_read_len` / `content_length` | 固定扇区块（默认 512B）流式读取，记录块大小、读取次数、请求字节总和与真实字节数 |
| 媒体内容校验 | `sha256` / `media_kind` / `media_valid` / `media_error` | 全文件 SHA-256，加 JPEG/PNG/TIFF/ISO-BMFF 容器尾部结构校验 |

媒体校验按内容签名识别（不看扩展名）：JPEG 必须以 `EOI(ff d9)` 结束、PNG 必须走到 `IEND`、
TIFF/DNG/CR2 校验 IFD 表落在文件边界内、MP4/MOV/CR3 沿顶层 box 链校验完整性且必须含 `moov`。
未知类型降级为“仅哈希校验”，标记 `media_unchecked`，不会误判。

## 命令

```bash
# 1. 扫描三张卡与两个盘，盘内按 <盘>/<卡号>/ 组织，清单输出到 manifests/
go run . manifest \
  --card card-1=/mnt/card1 --card card-2=/mnt/card2 --card card-3=/mnt/card3 \
  --disk disk-1=/mnt/disk1 --disk disk-2=/mnt/disk2 \
  --out manifests --sector 512 --workers 4

# 2. 以三卡清单为权威基准对账，隔离截断/损坏副本与多余文件
go run . reconcile \
  --card manifests/card__card-1.json --card manifests/card__card-2.json --card manifests/card__card-3.json \
  --disk manifests/disk__disk-1__card-1.json   # 每个 盘×卡号 一份，共 6 份 \
  --quarantine ./quarantine --quarantine-extra --out reconcile-report.json

# 3. 并行已校验拷贝到两个新盘（有界 worker 池，逐文件落盘后重读复核哈希）
go run . copy \
  --card-manifest manifests/card__card-1.json --card-manifest manifests/card__card-2.json --card-manifest manifests/card__card-3.json \
  --disk disk-1=/mnt/fresh1 --disk disk-2=/mnt/fresh2 \
  --sector 512 --workers 6 --quarantine ./quarantine --out copy-results.json
```

`reconcile --dry-run` 只出报告不移动文件；发现任何异常时进程退出码为 `1`，便于接入自动化流水线。

## 裁决状态

- `ok`：哈希一致且媒体结构完整；非媒体文件仅要求哈希一致（`media_unchecked`）。
- `truncated`：副本短于源文件或媒体容器尾部缺失（如 JPEG 丢 EOI）。
- `corrupt`：长度相同但 SHA-256 不一致，或媒体结构内部损坏。
- `missing`：盘上缺少该卡的该文件；`extra`：盘上存在卡清单中没有的文件。
- `source_media_invalid`：源卡自身媒体结构异常，需先处理源头，不能用任一副本反推。

## 测试

```bash
go test ./...
```

测试夹具注入了边界截断、同长度篡改、缺失、多余文件四类故障，并断言：
故障计数正确、坏副本被移入隔离区且原位置移除、`--dry-run` 不改动任何文件、
干净的并行拷贝重新对账全部 `ok`。
