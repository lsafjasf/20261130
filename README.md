# ASC MHL 拷贝核验

用于核对卡内 ASC MHL 清单与实际拷贝目录。工具只依赖 Go 标准库，按
`算法 + 大小 + 相对路径 + 摘要` 重组可去重的传输链，并输出稳定、可重复的
缺失、额外、内容变化和无法校验文件报告。

## 构建与运行

```bash
go build -o mhlverify .

./mhlverify -json \
  /card/ascmhl/0001_CARD.mhl \
  /backup/CARD
```

也可以直接传入清单所在目录。目录中的 `.mhl`、`.ascmhl` 会全部加载，清单
内的引用默认继续展开：

```bash
./mhlverify -output report.json /card /backup/CARD
```

常用参数：

- `-json`：向标准输出写完整 JSON 报告。
- `-output report.json`：原子写入同一份 JSON 报告。
- `-workers N`：限制并发哈希数量，默认最多 8。
- `-exclude path`：跳过相对路径、目录前缀或任一层同名目录/文件，可重复。
- `-hash sha1`：额外计算标准库支持的摘要，可重复。
- `-include-metadata`：不再默认排除 `ascmhl`、`asc-mhl`、`.ascmhl`。
- `-no-follow-references`：只加载显式指定的清单。

退出码：`0` 全部通过；`1` 存在差异；`2` 参数、解析或 I/O 错误。
引用清单不存在时会保留其余结果并以警告计入失败；可用
`-no-follow-references` 只核对显式加载的清单。

## 匹配规则

- 相对路径统一使用 `/`，但大小写严格保留。仅大小写不同的路径是两个不同
  的键，不会互相覆盖；报告会额外列出 `caseCollisions` 作为迁移风险提示。
- 传输链使用 `algorithm`、`size`、`relativePath`、`digest` 去重；SHA-256
  链同时填入 `sha256`。重试产生完全相同的记录时只增加 `occurrences`，不会
  改变缺失/额外结果。
- 同一路径存在多代记录时，验证采用加载顺序中的最新一代；`chain` 仍保留
  全部代际的唯一链路。
- 清单文件存在但大小或摘要不符记为 `changed`；路径不存在记为 `missing`；
  拷贝中多出的路径记为 `extra`。
- 清单只有标准库无法计算的算法（例如 `xxh64`）时，路径和大小仍会核对，
  但内容记为 `unverified`，不会误报为通过。
- 嵌套清单按其自身 history 根目录重定位到顶层拷贝根后再比较。

报告不包含时间戳，所有集合均排序；相同输入重复执行得到相同 JSON。`-output`
通过同目录临时文件加原子重命名写入，重试不会留下半份报告；报告若位于拷贝
根内，其自身路径会自动从扫描中排除。

## 库接口

```go
report, err := mhl.Verify(ctx, manifestPath, copyRoot)
if err != nil {
    return err
}
if !report.OK {
    // 检查 report.Missing、report.Extra、report.Changed 等。
}
```

需要控制排除项、并发数或引用加载时使用 `mhl.VerifyWithOptions`。链重组可
单独调用 `mhl.LoadChain` 和 `mhl.BuildTransferChain`。

## 限制

- 只校验普通文件；符号链接和其他特殊文件会进入 `scanIssues` 并导致失败。
- 标准库可计算 `md5`、`sha1`、`sha256`、`sha384`、`sha512`；其余 MHL
  算法只参与路径和大小核对。
- 不执行 Unicode 归一化，路径按文件系统和清单中的原始码点比较。
