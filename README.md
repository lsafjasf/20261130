# replaygate

用 Go 标准库实现的回放触发协调器。它解决进球瞬间回放服务器被连续触发、
导播台收到多个近似回包的问题：同一事件和同一入出点只派发一次；导播台始终
只准备一个片段；人工选片后，迟到回包只能留作审计，不能覆盖操作员的选择。

## 判定规则

1. **触发组**：以 `事件 ID + 归一化入出点` 为幂等键。同一键的后续触发
   `dispatch=false`，不会再次请求回放服务器。
2. **近似区间**：新触发的 `in` 和 `out` 与已有组分别相差不超过
   `tolerance_frames`（默认 2 帧）时，归入同一组。默认值可通过
   `NewWithConfig` 调整；`0` 表示必须完全相同。
3. **规范区间**：组内第一个触发的入出点成为规范区间。后续近似触发只增加
   计数，不会把组改到别的区间。
4. **回包去重**：回包按 `event_id + response_id` 或 `event_id + clip_id`
   去重。重试得到相同回包时只返回 `duplicate=true`，不重复登记片段。
5. **单片段准备**：没有人工锁时，只从已接受的回包中选一个片段准备播出。
   选择顺序是：距离所属触发区间最近、到达更早、`clip_id` 字典序更小。
   其余回包保留在快照中供审计，但不会进入播出队列。
6. **操作员锁**：`Select` 是人工选片，同时获取该事件的操作员锁。同一操作员
   可以改选；其他操作员不能抢占。
7. **迟到回包**：锁建立后到达的回包可记录为 `late_responses`，但
   `prepared_clip_id` 保持人工选择不变。重复触发或新的近似区间也不会改变
   人工选择。
8. **释放锁**：只有锁所有者可以 `Unlock`。释放后重新从已接受的、非迟到
   回包中按第 5 条选择；释放本身可重复调用。

## 快速演示

`examples/goal-replay.json` 复现完整事故：连续三次触发、三个近似片段、
人工选择 `clip-b`、随后一个迟到回包。

```bash
go run ./cmd/replaygate
go run ./cmd/replaygate -scenario examples/goal-replay.json
```

CLI 输出每个操作的判定以及最终快照。关键结果：

```json
{
  "steps": [
    {"index": 1, "op": "trigger", "trigger": {"dispatch": true, "duplicate": false}},
    {"index": 2, "op": "trigger", "trigger": {"dispatch": false, "duplicate": true}},
    {"index": 3, "op": "trigger", "trigger": {"dispatch": false, "duplicate": true}}
  ],
  "snapshot": {
    "prepared": [
      {"event_id": "goal-2026-11-30", "clip_id": "clip-b", "manual": true, "locked_by": "director-1"}
    ]
  }
}
```

## 库接口

```go
gate := replaygate.New()

first, _ := gate.Trigger(replaygate.TriggerRequest{
    EventID: "goal-2026-11-30",
    Range:   replaygate.Range{In: 1200, Out: 1320},
})
// first.Dispatch == true

retry, _ := gate.Trigger(replaygate.TriggerRequest{
    EventID: "goal-2026-11-30",
    Range:   replaygate.Range{In: 1201, Out: 1320},
})
// retry.Dispatch == false, retry.GroupID == first.GroupID

resp, _ := gate.AcceptClip(replaygate.ClipResponse{
    EventID: "goal-2026-11-30",
    ClipID:  "clip-a",
    Range:   replaygate.Range{In: 1200, Out: 1320},
})

selected, _ := gate.Select("goal-2026-11-30", "clip-a", "director-1")
late, _ := gate.AcceptClip(replaygate.ClipResponse{
    EventID: "goal-2026-11-30",
    ClipID:  "clip-late",
    Range:   replaygate.Range{In: 1200, Out: 1320},
})
// late.Locked == true, late.PreparedClipID == "clip-a"

prepared, _ := gate.Prepared("goal-2026-11-30")
// prepared.ClipID == "clip-a", prepared.LockedBy == "director-1"
```

主要方法：

- `Trigger(TriggerRequest) (TriggerResult, error)`：登记触发并决定是否派发。
- `AcceptClip(ClipResponse) (AcceptResult, error)`：接收服务器回包。
- `Select(eventID, clipID, operatorID) (Selection, error)`：人工选片并加锁。
- `Unlock(eventID, operatorID) error`：释放操作员锁。
- `Prepared(eventID) (PreparedReplay, bool)`：取当前唯一准备播出的片段。
- `Event(eventID)` / `Snapshot()`：获取稳定排序的审计快照。

回包带 `trigger_id` 时严格使用该组；否则按事件内最近的已知区间匹配。事件
未知、触发组未知、区间超出容差、非锁所有者操作都会返回可 `errors.Is`
判断的错误。

## 场景文件

```json
{
  "tolerance_frames": 2,
  "operations": [
    {"op": "trigger", "event_id": "goal", "in": 1200, "out": 1320},
    {"op": "clip", "event_id": "goal", "clip_id": "a", "in": 1200, "out": 1320},
    {"op": "select", "event_id": "goal", "clip_id": "a", "operator_id": "director-1"},
    {"op": "clip", "event_id": "goal", "clip_id": "late", "in": 1200, "out": 1320},
    {"op": "unlock", "event_id": "goal", "operator_id": "director-1"}
  ]
}
```

支持 `trigger`、`clip`（别名 `response`/`server`）、`select`（别名 `lock`）、
`unlock`（别名 `release`）。区间也可写成 `"range": {"in": ..., "out": ...}`。
任一操作失败时返回从 1 开始的步骤号和具体原因。

## 并发与边界

- 网关用单个互斥锁串行化触发、回包和选片判定；并发重复触发也只会派发一次。
- 人工选片必须引用已接收的片段，避免拼写错误把播出切到不存在的 clip。
- 事件 ID 去首尾空白但保留大小写；区间单位是帧。
- 不同事件互不影响；同一事件允许存在真正不同的区间组，但事件仍只准备一个
  当前片段。

验证：

```bash
gofmt -w *.go cmd/replaygate/*.go
go test ./...
go test -race ./...
go vet ./...
```
