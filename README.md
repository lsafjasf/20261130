# VCA 增益合成引擎

纯 Go 标准库实现，用于把通道 fader、多个 VCA fader 和嵌套 VCA 合成为逐样本的最终线性增益。

## 增益规则

对通道 `c`：

```text
G(c) = f(c) * product(f(v) for v in ControllingVCAs(c))
```

对 VCA `v`：

```text
G(v) = f(v) * product(f(a) for a in Ancestors(v))
```

`ControllingVCAs(c)` 和 `Ancestors(v)` 都是**去重后的集合**。只要一个 VCA 能通过直接或嵌套成员关系控制通道，它对该通道就只乘一次。通道自己的 fader 也只乘一次。

这条规则用于消除重叠成员和菱形嵌套造成的重复增益。例如：

```text
master VCA
├── dialogue VCA
│   └── dialogue channel
└── dialogue channel          # 同一条通道又被直接分配到 master
```

最终增益仍为：

```text
dialogue fader * dialogue VCA fader * master VCA fader
```

而不是重复乘 `master VCA fader`。

## 使用

```go
builder := vca.NewBuilder()
_ = builder.AddChannel("dialogue")
_ = builder.AddVCA("dialogue-vca")
_ = builder.AddVCA("all-vca")
_ = builder.AssignChannel("dialogue-vca", "dialogue")
_ = builder.AssignChannel("all-vca", "dialogue")
_ = builder.AssignVCA("all-vca", "dialogue-vca")

topology, err := builder.Snapshot() // 冻结成员关系并检测环路
if err != nil {
    log.Fatal(err)
}

mixer, err := vca.NewMixer(topology)
if err != nil {
    log.Fatal(err)
}

update := &vca.GainUpdate{
    Channels: map[vca.ChannelID]float64{"dialogue": 0.8},
    VCAs:     map[vca.GroupID]float64{"dialogue-vca": 0.5, "all-vca": 0.9},
}
frame, err := mixer.ProcessSample(update)
if err != nil {
    log.Fatal(err)
}

fmt.Println(frame.Channels["dialogue"]) // 0.8 * 0.5 * 0.9 = 0.36
fmt.Println(frame.VCAs["all-vca"])      // 0.9
```

`GainFrame` 同时包含 `Channels` 和 `VCAs` 的最终增益。每次 `ProcessSample` 都会先原子提交该样本的 fader 更新，再在同一个锁内合成整帧，避免更新与读取交错导致同一帧使用不一致的 fader 状态。

`ProcessSamples` 可处理一串逐样本更新。需要连续采样时，也可在每次音频回调中调用 `ProcessSample(nil)`。

## 快照与环路

- `Builder` 只用于工程加载或编辑阶段，不能并发使用。
- `Snapshot` 是不可变索引，包含直接成员、父 VCA、传递受控通道和每个通道的去重控制 VCA 集合。
- 构建快照时会在返回前检测 VCA 环路。
- 环路返回 `*vca.CycleError`，其中 `Path` 形如 `[a b c a]`；同时支持 `errors.Is(err, vca.ErrCycle)`。
- 重复的成员分配会被合并，不会造成重复增益。
- fader 必须是有限且非负的线性幅值；合法更新为全有或全无，非法更新不会部分写入。

## 验证

```sh
go test -race ./...
go vet ./...
```
