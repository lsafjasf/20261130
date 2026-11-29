# clipid

相机在换电池 / 恢复出厂后会把 clip 计数器重置回 `C0001`，导致两个拍摄日
出现同名文件，拷到同一块离线盘时互相覆盖。`clipid` 用四要素重建每条素材的
确定性身份，并据此生成可迁移命名与分级冲突清单。它**不会**给同名文件加随机
后缀，也**不会**覆盖任何已有数据。

## 唯一身份模型

每条 clip 的身份由以下四要素组成，全部带证据来源（container / sidecar /
directory-meta / path / mtime / missing）：

| 要素 | 取值来源（按优先级） |
| --- | --- |
| 设备序列 `serial` | MP4/MOV `udta` 内嵌文本、同名 sidecar XML/JSON、目录级 `camera.meta` |
| 拍摄日期 `shootDate` | 容器 `mvhd` 创建时间、sidecar 日期字段、路径中的日期目录、文件 mtime |
| 起始 timecode | 容器 `udta`、sidecar 字段、文件名内嵌 timecode |
| 文件哈希 | 全量流式 SHA-256（命名默认取前 8 位，完整值写入清单） |

身份键：

```
SERIAL | YYYYMMDD | HHMMSSFF | <full SHA-256>
```

## 迁移命名

```
<dest>/<YYYYMMDD>/<YYYYMMDD>_<SERIAL>_<HHMMSSFF>_<hash8>.<ext>
```

示例：`20261129_A7S3_12AB3456_08300000_ca9d3376.mp4`

- 缺失字段使用显式占位符 `NOSN` / `NODATE` / `NOTC`，并标记 `weak_identity`，
  此时哈希承担唯一性，绝不静默猜测。
- 当两个不同 SHA-256 的短前缀碰撞时，前缀按 `8 → 12 → 16 → 24 → 32`
  确定性升级，32 即完整摘要；过程不含任何随机量，重复运行结果一致。
- 字节相同（同 SHA-256）的文件共享同一规范槽位，按精确重复处理而不是制造
  新名字。

## 冲突清单分级

| kind | 含义 | 处置 |
| --- | --- | --- |
| `original_name_collision` | 不同路径下出现同名 clip（换电重号的典型特征） | 迁移到确定性新名 |
| `identity_collision` | 序列+日期+timecode 证据重复（午夜/timecode 复位） | 哈希槽位区分，提示核对卷次 |
| `exact_duplicate` | SHA-256 完全一致 | 跳过，仅保留一份规范拷贝 |
| `target_name_collision` | 哈希升级后槽位仍碰撞 | 阻断 apply，禁止覆盖 |
| `weak_identity` | 序列/日期/timecode 有缺失 | 保留哈希命名，补全元数据前勿清理原件 |

## 用法

```bash
# 1. 只分析，输出 JSON 身份清单（默认 dry-run，不写素材）
clipid scan -root /mnt/offline -dest /mnt/restored -format json -out manifest.json

# 2. 人类可读的冲突台账与迁移计划
clipid scan -root /mnt/offline -dest /mnt/restored -format text

# 3. 预演复制动作（默认 -dry-run=true）
clipid apply -root /mnt/offline -dest /mnt/restored

# 4. 确认后执行；先写 .part 临时文件再硬链接入位，目标已存在则阻断
clipid apply -root /mnt/offline -dest /mnt/restored -dry-run=false \
  -journal restore-journal.jsonl
```

安全保证：

- `apply` 遇到已存在目标一律 `blocked`，从不截断或覆盖。
- 每个动作写入追加式 JSONL journal，含时间、动作、源、目标、字节数。
- 源目录只读，复制完成后校验大小；原件保留，由人工核对清单后再处置。

## 离线盘已经发生覆盖的说明

被覆盖而未留副本的字节无法从文件系统恢复。应先停止写入该盘，从备份 / 回收站
/ 录像机原卡恢复缺失素材后，再用 `clipid scan` 对恢复出的多根目录统一建身份
（`-root` 可重复传入），后续迁移即不会再互相覆盖。

## 演示与测试

```bash
go run ./cmd/demo-gen /tmp/demo-offline   # 生成换电后 C0001 重号的夹具
clipid scan -root /tmp/demo-offline -format text
go test ./...
```

容器解析为纯标准库实现的 ISO BMFF atom 遍历（`ftyp`/`mvhd`/`udta`），
不依赖第三方 demuxer；MXF/BRAW/R3D 等格式会被识别并纳入哈希身份，容器内
字段缺失时通过 sidecar 与路径证据补齐。
