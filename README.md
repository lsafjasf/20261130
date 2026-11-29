# fanreducer

面向采访录音的风扇噪声分析器。它读取 WAV，区分高速相机机身风扇与真实环境声，按时间输出降噪建议，并保留检测到的句子起止。实现只使用 Go 标准库，不修改原始音频。

判定同时使用三类证据：

- **频谱谐波**：搜索低频基频，验证最多 20 个谐波的局部峰值、相对底噪的突出度和连续覆盖度。
- **转速周期**：跟踪基频轨迹，在短句间隙内插值，去线性漂移后用周期图估计转速调制周期。
- **语音活动**：自适应分位底噪、能量余量、频谱通量、滞回与短缺口合并，避免把稳定风扇当成人声，也避免切断句首句尾。

## 快速使用

```bash
go run . -in interview.wav -format text
go run . -in interview.wav -out report.json -blades 7
go build -o fanreducer .
./fanreducer -in interview.wav -format json
```

输入支持 RIFF/WAVE 的 PCM 8/16/24/32 位和 IEEE float 32/64 位；多声道会下混为单声道分析。输出默认是 JSON，使用 `-format text` 可得到便于人工检查的文本报告。

## 分段动作

`suggestions` 是首尾相接、按时间排序的处理区间。每个区间包含秒和采样点边界，便于直接生成陷波链或交给剪辑软件。

| action | 含义 |
|---|---|
| `notch_fan_harmonics` | 非语音段存在稳定风扇谐波；按 `harmonics_hz` 设置窄带陷波 |
| `adaptive_harmonic_notch` | 对白段仍有风扇证据；动态窄带处理，句首句尾保留保护带 |
| `preserve_ambience` | 未形成稳定风扇谐波；保留真实环境声，避免宽带误删 |
| `preserve_dialogue_ambience` | 句段没有风扇证据；保留对白及其环境底噪 |

风扇区间给出 `fundamental_hz`、`harmonics_hz`、`notch_depth_db` 和 `notch_q`。`notch_q` 按约 12 Hz 带宽由基频换算，实际插件若使用固定 Q，应以所列频率为准。`agc_compensation_db` 表示该段底噪相对全片最低非语音底噪的抬升量。

`preserve_sentence_edges=true` 的区间带有 `edge_guard_ms`（默认 120 ms）。句子的原始边界在 `sentences[].start_s/end_s`，处理区间边界在 `padded_start_s/padded_end_s`；两者都同时给出采样点。建议在保护带内只做窄带谐波处理，不使用噪声门或硬切。

## JSON 结构

```json
{
  "sample_rate": 48000,
  "duration_s": 18.42,
  "fan": {
    "detected": true,
    "fundamental_hz": 168.4,
    "blade_pass_period_ms": 5.9,
    "blades": 7,
    "rpm_modulation_period_s": 3.8,
    "rpm_period_confidence": 0.81,
    "estimated_rpm": [1418, 1493],
    "stable_speed": false
  },
  "agc": {
    "agc_like_ramp": true,
    "noise_floor_min_db": -48.2,
    "noise_floor_max_db": -39.6,
    "noise_floor_range_db": 8.6
  },
  "sentences": [
    {
      "start_s": 1.24,
      "end_s": 3.88,
      "start_sample": 59520,
      "end_sample": 186240,
      "padded_start_s": 1.12,
      "padded_end_s": 4.0,
      "confidence": 0.73
    }
  ],
  "fan_events": [],
  "suggestions": [
    {
      "start_s": 1.12,
      "end_s": 4.0,
      "start_sample": 53760,
      "end_sample": 192000,
      "action": "adaptive_harmonic_notch",
      "confidence": 0.78,
      "fundamental_hz": 168.4,
      "harmonics_hz": [168.4, 336.8, 505.2],
      "notch_depth_db": 14.5,
      "notch_q": 14.0,
      "noise_floor_db": -43.1,
      "agc_compensation_db": 5.1,
      "preserve_sentence_edges": true,
      "edge_guard_ms": 120,
      "speech_overlap_ratio": 0.91
    }
  ]
}
```

## 参数

| 参数 | 默认值 | 说明 |
|---|---:|---|
| `-in` | 必填 | 输入 WAV；也可作为唯一位置参数传入 |
| `-out` | `-` | 输出路径，`-` 表示标准输出 |
| `-format` | `json` | `json` 或 `text` |
| `-min-fan-hz` | `40` | 风扇基频搜索下限 |
| `-max-fan-hz` | `500` | 风扇基频搜索上限 |
| `-blades` | `0` | 叶片数；大于 0 时由基频换算 RPM 区间 |
| `-speech-guard-ms` | `120` | 句子首尾保护带 |
| `-vad-margin-db` | `7` | 语音起始高于局部底噪的门限 |
| `-max-segment-s` | `4` | 非语音建议的最大分段长度 |
| `-frame-ms` | 自动 | STFT 窗长毫秒 |
| `-hop-ms` | 窗长/4 | STFT 帧移毫秒 |

`estimated_rpm` 将检测到的基频视为叶片通过频率。如果实际最低强谐波是电机基频而非叶片通过频率，请关闭 `-blades` 或先按电机极数与叶片数换算出正确比例。

## 边界与建议

- 这是分析/建议工具，不直接生成降噪后的 WAV；它给出去噪链所需的频率、深度、Q 和分段。
- 句界来自语音活动检测，不是语音识别文本边界。长句中间若有明显停顿，可能被拆成多个句子段。
- 若整段采访几乎没有停顿，风扇与持续元音的区分证据会减少；报告会在 `warnings` 中提示。
- 风扇与对白同频时，窄带陷波只能减小稳态分量，不能无损分离。优先使用谐波陷波，不建议用宽带门限压底噪。
- 单声道下混用于分析；若左右声道风扇相关程度不同，可先检查原始声道再决定处理总线。

## 验证

```bash
go test ./...
go vet ./...
```

测试包含 FFT 往返、WAV 多格式解码、CLI JSON/文本输出，以及“变频风扇谐波 + 三段对白 + AGC + 宽带环境底噪”的合成采访端到端用例。
