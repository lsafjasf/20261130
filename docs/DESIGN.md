# 有界帧重建与音频连续策略设计

## 问题

外部摄像机 `ext_cam_01` 相对演播室基准晚 0.5 帧（50 fps 下 = 10 ms）。
现有 frame sync 在每次切镜头时重新锁定到整帧网格，把这 0.5 帧相位差
一次性"吃掉"，造成音视频相位跳变（每次切换 10 ms，可累积）。

## 总体思路：有界亚帧重建

不切镜头时不动整帧。输出时钟锁定演播室基准，输入帧进入深度 4 的
FIFO；输出相位用两个相邻输入帧做亚帧插值（anchor 相位约 0.25，
落在半帧偏移窗口中央），并用极慢漂移（0.0001 帧/输出帧）吸收时钟
偏差。相位被约束在 `[0, 0.5)` 区间内——永远不跨越整帧边界，
因此切镜头时输出相位连续，A/V 无跳变。

整帧调整只在缓冲水位越界时发生，且每次都必须写证据台账。

### 水位与阈值

| 参数 | 值 | 含义 |
|---|---|---|
| `b_lo` | 0.5 帧 | 欠载水位：fill_ema 低于此值触发补帧 |
| `b_hi` | 3.0 帧 | 过载水位：fill_ema 高于此值触发整帧调整 |
| `hard_hi` | 4.5 帧 | 硬上限：越过即 fail-closed |
| `fill_ema_alpha` | 0.1 | 水位指数平滑系数，抗毛刺 |
| `max_consec_dup` | 2 | 连续冻结帧上限，超过则升一级处理 |
| `max_skip` | 4.0 帧 | 单次事件允许跳过的最大帧数 |
| `av_hard_ms` | 40 ms | A/V 偏移硬门限，超过 fail-closed |

## 音频连续策略

音频永远不做硬跳。所有整帧级调整在音频侧用交叉淡化实现：

- 跳过（过载）：丢弃一段音频时，接缝两侧各 5 ms 做等功率
  crossfade，记 `audio_skip_fade`。
- 欠载：无新音频时重复末段并淡出处理，记 `audio_underrun_fade`，
  不输出爆音。
- 视频冻结/丢帧本身不动音频（freeze 模式），A/V 偏移由水位
  控制器在后续若干帧内缓慢收回，避免一次性相位跳变。

## 三种整帧调整模式对比

| 维度 | freeze（冻结） | drop（丢帧） | delay（延迟） |
|---|---|---|---|
| 过载动作 | 丢 1 帧视频，音频不动 | 丢 1 帧视频 + 音频淡化跳过 | 不丢，插入 +1 帧延迟步进 |
| 欠载动作 | 重复末帧（不超过 2 连） | 同 freeze | 同 freeze |
| A/V 偏移 | 短时不超过 20 ms，缓慢收敛 | 0 ms（音视频同步跳过） | 0 ms |
| 新增延迟 | 0 | 0 | +1 帧（2.25 到 3.25 帧） |
| 观感 | 静帧瞬间可察觉 | 音频接缝有淡化，最连贯 | 完全无损，但延迟阶跃 |
| 适用 | 对话/访谈（画面静止可接受） | 直播常态（音画同步优先） | 录播/可容忍延迟的链路 |

延迟模式把突发吸收进更深的缓冲，是唯一不产生内容损失的模式，
代价是端到端延迟 +20 ms 且 `delay_step` 必须留证据。

## 基线（现有 frame sync）

每次切镜头重新锁定整帧网格：相位跳变 0.5 帧/次，A/V 偏移按
10 ms/次累积；burst 场景下累积到 50 ms 超过 `av_hard_ms`，
fail-closed。三种新模式在所有场景下切换相位跳变不超过 0.0001 帧。

## 证据台账

任何整帧调整（`video_drop` / `video_dup` / `delay_step` /
`audio_skip_fade` / `audio_underrun_fade` / `baseline_realign` /
`fail_closed`）都追加一条 JSONL 记录：

- 哈希链：`record_hash = sha256(prev_hash + canonical_json)`，
  首条 `prev_hash` 为 64 个 0，篡改任何一条即断链。
- 每条含：`seq`、`event_type`、`mode`、`source_id`、`t_out_s`、
  `skip_v_frames` / `skip_a_frames`、`reason`、触发时的
  `thresholds` 快照。
- 每次运行以 `ledger_open` 开始、`ledger_close`（含事件计数）
  结束；`summary.json` 记录每条台账的尾部哈希，可独立复核。

## 复现

```sh
python3 sim/frame_sync.py            # 生成 artifacts/evidence/*
python3 sim/frame_sync.py --verify   # 校验所有台账哈希链
```
