# Mixroute

混音调音台的有向处理图规划器。它把每条 send 当作一条有向边，在批处理后仍按声明顺序保留连接，并在执行 send 前展示效果顺序、每条输入信号的完整路径和所有反馈环。

## 运行

```bash
go run ./cmd/mixroute -input examples/parallel.json
go run ./cmd/mixroute -input examples/parallel.json -execute
```

也可以从标准输入读取：

```bash
cat examples/parallel.json | go run ./cmd/mixroute
```

不带 `-execute` 时只做预检。带 `-execute` 时仍会先完整打印计划；存在反馈环则会在第一个 send 执行前阻断。

并联压缩器示例的关键输出：

```text
Effect order:
  1. vocal-bus [bus]
  2. compressor [compressor]

Signal paths:
  [vocal]
    vocal -> vocal-bus -> compressor -> master
    vocal -> vocal-bus -> master
```

## 输入格式

```json
{
  "nodes": [
    {"id": "vocal", "kind": "source", "label": "Lead Vocal"},
    {"id": "bus", "kind": "bus"},
    {"id": "compressor", "kind": "compressor"},
    {"id": "master", "kind": "output"}
  ],
  "sends": [
    {"from": "vocal", "to": "bus"},
    {"from": "bus", "to": "compressor"},
    {"from": "compressor", "to": "master"},
    {"from": "bus", "to": "master"}
  ]
}
```

`kind` 可取 `source`、`bus`、`effect`、`compressor`、`output`。`sends` 也接受别名 `routes` 或 `edges`，但只能使用其中一个。

批处理可以追加到 `batches`，按数组顺序原子应用；每个 batch 内的 send 顺序不会因 map 遍历而改变：

```json
{
  "nodes": [
    {"id": "vocal", "kind": "source"},
    {"id": "master", "kind": "output"}
  ],
  "sends": [
    {"from": "vocal", "to": "master"}
  ],
  "batches": [
    {
      "nodes": [
        {"id": "compressor", "kind": "compressor"}
      ],
      "sends": [
        {"from": "vocal", "to": "compressor"},
        {"from": "compressor", "to": "master"}
      ]
    }
  ]
}
```

## 行为保证

- 图的节点和 send 使用切片保存，分析时按插入顺序遍历；批处理只在尾部追加，不会重排已有连接。
- 效果顺序使用稳定拓扑排序；同一层节点按声明顺序决定先后。
- 每条 `source` 到每个 `output` 的所有简单路径都会在执行前列出。
- 反馈环使用有向图简单环枚举检测并全部展示；检测到环后 `Plan.Execute` 不会调用任何执行回调。
- batch 先完整校验再提交，失败不会留下部分节点或连接。

## 验证

```bash
go test ./...
go vet ./...
```
