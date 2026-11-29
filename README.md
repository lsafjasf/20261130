# RTP 对白去重与连续性证据

用于远程嘉宾音频链路：浏览器完成混音后，以解码 PCM 包进入本地调音台。
去重器只使用 RTP 包序号、RTP 时间戳和本地样本位置，不读取样本振幅，也不使用
电平门限。

## 判定规则

每个 `RtpDeduplicator` 实例可同时处理多个 SSRC，每个 SSRC 维护独立的连续性
epoch。包按以下顺序处理：

1. 同一 epoch 内已接收过的 RTP 序号：判为重传并丢弃，即使浏览器把它重新放到了
   更晚的本地样本位置。
2. 与断线前 `(sequenceNumber, rtpTimestamp)` 完全相同的延迟旧包：判为重传并丢弃。
3. 已占用的 RTP 时间戳：判为同一源帧重复。
4. 本地 `[localStartSample, localStartSample + samples.length)` 区间已占用，且重合
   比例达到默认 50%：判为本地位置重复。
5. 序号大幅回退、但本地时间轴仍向前：判为旧包，不污染新流。

本地区间重合低于重复比例时保留音频，并写入 `placement-overlap` 证据，方便排查
重采样边界，而不是用能量大小决定删除。

## 断线连续性

以下信号会把 SSRC 推进到新的 epoch：

- RTP 序号大幅回退，且本地样本位置继续向前；
- 缺失包数达到 `disconnectAfterMissingPackets`（默认 500）；
- 本地样本缺口达到 `disconnectAfterLocalGapMs`（默认 2000 ms）；
- `arrivalTimeMs` 缺口达到 `disconnectAfterArrivalMs`（默认 2000 ms）；
- RTP 时间戳大幅回退；
- 采样率变化。

`reconnected` 事件同时保存断线前包、断线后包、epoch、原因以及 RTP/本地样本缺口。
账本在重连时不会清空，默认也不丢弃历史；可通过 `maxEvidenceRecords` 设置显式上限，
超出时摘要中的 `droppedEvidenceEvents` 会增加。乱序补齐另记为 `gap-filled`。

## 接入

```ts
import { RtpDeduplicator } from "./src/index.js";

const dedup = new RtpDeduplicator();

const result = dedup.process({
  ssrc,
  sequenceNumber,
  rtpTimestamp,
  localStartSample, // 调音台时间轴上的第一个样本，不能使用到达顺序推算
  sampleRate,
  samples, // Float32Array；内容不参与去重
  arrivalTimeMs, // 可选，仅用于识别长传输中断
});

if (result.accepted) {
  localMixer.write(result.packet!.samples, result.packet!.localStartSample);
}

// 持久化审计链，重连后仍包含断线前后的配对证据
const audit = dedup.exportEvidence();
```

`localStartSample` 必须与本地调音台使用同一采样率、同一 epoch 的样本帧编号。
断线后如果本地时间轴重新归零，应提供真实的 `arrivalTimeMs`，否则仅凭元数据无法
区分“旧包延迟到达”和“新流从零开始”。

## 验证

```bash
npm install
npm test
npm run demo
```

测试覆盖移位重传、改写序号后的本地区间碰撞、静音/极低电平保留、乱序补包、
序号回绕、本地时间轴重定基和断线重连后的旧包识别。
