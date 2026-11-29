# transitionguard

节目总线（PGM）和预览总线（PVW）共用一个转场引擎时的排他仲裁与逐帧审计工具。
它复现“操作员在同一帧按下两个转场键后黑屏”的冲突，并把规则固化为：

- **同一时刻只有一个转场拥有引擎**，第二个请求不会被丢弃、覆盖或静默合并。
- 忙时到达的请求进入 **FIFO 队列**，并写入一条 `queued` 冲突记录。
- 活动请求可中止，排队请求可撤销；中止活动请求会回到转场前的稳定总线状态。
- 每一帧都保存按钮状态、引擎/总线状态、输出混合比例与事件，可逐帧复核黑屏。
- PGM/PVW 的提交在同一把锁内原子完成，不会出现一条总线已切换、另一条还没切的中间态。

纯 Go 标准库实现，无第三方依赖。

## 冲突规则

程序侧和预览侧按钮进入同一个仲裁器。有效请求的结局只有三种：

| 结局 | 条件 | 是否占用引擎 |
|---|---|---|
| `active` | 引擎空闲 | 是，成为唯一 owner |
| `queued` | 引擎已有 owner | 否，按提交顺序排队并记录冲突 |
| `rejected` | 参数非法、目标离线、重复 ID、队列已满 | 否，立即记录拒绝原因 |

“统一忽略第二个请求”不在此列。只要请求 ID 不同且参数有效，第二个请求就进入
队列；前一个完成后它会实际执行。重复 ID 会被明确拒绝，但按钮、帧号、拒绝原因
仍然保留在轨迹里，不会从报告消失。

关键不变式：

1. `active` 最多一个；只有它能让 `elapsed` 前进。
2. 队列按接受顺序启动，后到的请求不能插队替换先到的请求。
3. 请求的默认目标在**启动时**解析；排队期间总线交换不会让请求捕捉过期目标。
4. `cut` 固定为一帧完成；其他类型按 `duration_frames` 推进。
5. 完成提交时同时更新 PGM/PVW；取消活动请求时两台总线保持转场前状态。
6. 初始总线源离线、目标源离线、队列满都会显式失败，不制造无信号输出。

每次有效转场都是同一条 PGM↔PVW 路线：从启动时的 PGM 源过渡到解析后的目标
（默认是启动时的 PVW 源）；提交时 `PGM = 目标`，若目标来自 PVW，则同时
`PVW = 旧 PGM`。按钮上的 `program` / `preview` 只表示请求来源、归属和取消范围，
不会创建第二条并行的转场路径。

## 取消规则

- `Cancel(id)`：活动请求立即中止并释放 owner；它的目标从未提交，所以 PGM/PVW
  回到/保持在转场前状态。排队请求从队列移除，永不启动。
- `CancelBus(bus)`：中止该总线当前拥有的活动请求，并撤销该总线所有排队请求；
  另一条总线的活动请求和队列保持不变。
- 已完成、已撤销、已拒绝或未知 ID 的取消是显式 `cancel_noop`，同样记录按钮和原因。
- 取消按钮本身始终进入当帧按钮集合，即使它没有取消任何请求。

取消发生的帧不会继续推进该请求。释放后的队列在下一帧启动，保证每帧最多一个
转场推进。

## 运行

```sh
go run .                 # 内置“同帧双触发”演示，输出文本逐帧轨迹
go run . -demo -format json
go run . -in examples/simultaneous.json -format json
go run . -in examples/cancel-queued.json -format text
go run . -in scenario.json -format json -out report.json
go test ./...
go test -race ./...
```

`-settle` 默认开启：脚本帧播放完后继续推进，直到活动请求完成且队列清空。
`-max-settle` 默认 10000 帧，防止错误场景无限运行。发现黑屏帧时进程退出码为
`1`；输入或参数错误退出码为 `2`。

## 场景格式

`frames` 的每个元素是一帧；同一元素里的 `buttons` 都在该帧推进前到达，因此
“同时触发两次”就是同一帧放两个转场按钮。

```json
{
  "name": "same-frame double trigger",
  "fps": 25,
  "program": "cam1",
  "preview": "cam2",
  "sources": [
    {"id": "cam1", "name": "wide"},
    {"id": "cam2", "name": "close"},
    {"id": "cam3", "name": "graphics", "online": true}
  ],
  "default_duration_frames": 12,
  "max_queue": 32,
  "frames": [
    {
      "buttons": [
        {
          "button": "program_transition",
          "request": {"id": "pgm-1", "kind": "mix", "duration_frames": 8}
        },
        {
          "button": "preview_transition",
          "request": {"id": "pvw-1", "kind": "mix", "duration_frames": 8}
        }
      ]
    },
    {},
    {
      "buttons": [
        {"button": "cancel", "cancel_id": "pvw-1", "reason": "preview abort"}
      ]
    }
  ],
  "settle": true
}
```

`button` 取 `program_transition`、`preview_transition` 或 `cancel`。转场请求可省略
`bus`，由按钮推导；显式写出时必须与按钮一致。`to` 为空时在启动时解析为当时的
另一条总线源。

## 逐帧记录

每个 `FrameRecord` 同时包含：

- `buttons`：本帧所有已知按钮的布尔状态；没有按下也记录为 `false`。
- `button_events`：每次按下的完整记录，包括 `accepted`、`result`、失败原因。
- `started` / `completed` / `cancelled` / `rejected` / `conflicts`：本帧状态迁移。
- `state`：`program`、`preview`、`engine_state`、`active`、`queue`、`output`、`black`。

转场中的 `output` 给出 `from`、`to` 与 `mix`；空闲时 `source` 就是 PGM 源。
`black` 只有在真实无可用信号时才为 `true`，并由测试断言冲突场景始终为 `false`。

报告还包含每个请求的生命周期（提交/启动/结束帧、最终状态、解析目标、取消或拒绝
原因）以及汇总计数 `completed`、`cancelled`、`rejected`、`queued_conflicts`、
`black_frames`、`max_queue_depth`。

## 代码结构

- `internal/engine/types.go`：总线、请求、快照、逐帧记录与报告结构。
- `internal/engine/engine.go`：初始化、状态快照、报告与互斥锁 owner。
- `internal/engine/request.go`：提交/排队/拒绝/取消规则。
- `internal/engine/step.go`：逐帧推进、队列启动、原子提交。
- `main.go`、`scenario.go`、`render.go`：场景回放、CLI 与文本报告。

测试覆盖同帧双触发、FIFO、排队取消、活动取消回滚、离线目标、重复 ID、队列上限、
每帧按钮/数组完整性、`cut` 一帧完成以及并发提交下“恰好一个 owner”。
