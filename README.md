# 20261130

Repository initialized for 20261130.

## slomoctl — 慢动作切出双时钟控制

超慢素材回到实时节目时，现场声保持 1.0x 不变，视频时钟通过梯形变速
爬坡（受服务器最大倍率与加速度约束）在句子边界精确追平节目时间轴。
对齐只靠速率积分实现，不施加任何全局偏移；切出残差被如实上报。

```sh
go build -o slomoctl . && ./slomoctl -slow 0.25 -maxrate 3.0 -accel 0.5
go test ./...
```

- `clock.go` — 现场声时钟（固定 1.0x）与视频时钟（纯速率积分）
- `ramp.go` — 梯形速率剖面与二分求解器
- `planner.go` — 句子边界感知的切出规划
- `controller.go` — 双时钟控制器，残差只上报不修正
