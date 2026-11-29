# 相机预录恢复（camera-prerecover）

从循环覆盖的相机预录文件中恢复触发点之前的素材。工具不会把损坏 GOP、
缺失参考帧或解码错误补成黑场；无法完整解码时只输出诊断报告并阻止成片。

## 恢复规则

恢复起点由三条时间线共同决定：

1. **视频关键帧**：找出仍保留的、可独立解码的关键帧。`K` 标记只是候选，
   还会用 `ffmpeg -xerror -err_detect explode` 从候选关键帧一直解码到触发点。
2. **PTS**：所有时间统一换算为相对源文件起点的秒数，并检查恢复区间内的
   PTS 缺口。容器起点、关键帧 PTS 和触发点均写入报告。
3. **PCM 样本**：读取首个可解码音频帧的 PTS、`nb_samples` 和采样率。若
   音频起点晚于视频关键帧，不会提前开始并伪造静音；恢复起点取两者的安全交集。

候选起点的选择过程：

- 请求起点 = `触发偏移 - 预录秒数`（未指定预录秒数时为源文件起点）。
- 若请求起点之前已有关键帧，可从请求起点精确裁切；该关键帧作为解码锚点。
- 若缓冲区头落在 GOP 中间，则跳到下一个能完整解码的关键帧。
- 若候选关键帧或其后任何一段解码失败，继续检查后续关键帧；全部失败则阻止导出。
- 导出前严格解码源片段，导出后再对成片做一次独立严格解码。

## 环境

- Python 3.10+
- FFmpeg / ffprobe（需要 `ffmpeg`、`ffprobe` 在 `PATH` 中）
- 可选环境变量：`FFMPEG_BIN`、`FFPROBE_BIN`

```bash
python3 -m pip install -e .
```

也可以不安装，直接在仓库根目录运行 `python3 -m prerecover ...`。

## 使用

预录文件已经以触发点结束，导出触发前 5 秒：

```bash
prerecover /camera/buffer/event.mov \
  --pre-roll 5 \
  --output-dir ./recovered
```

触发点在文件时间轴的第 8.5 秒：

```bash
prerecover /camera/buffer/event.mov \
  --trigger 8.5 \
  --pre-roll 6 \
  --output-dir ./recovered
```

只分析并做严格解码，不写成片：

```bash
prerecover /camera/buffer/event.mov \
  --pre-roll 5 \
  --output-dir ./analysis \
  --dry-run \
  --json
```

输出目录包含：

- `pre-event.mp4`：可用 H.264/AAC 播放的完整事件前片段（仅成功时存在）。
- `recovery-report.json`：机器可读的完整分析结果。
- `recovery-report.md`：关键帧、PTS、PCM 样本、缓冲缺口和解码诊断。

命令行选项：

| 选项 | 说明 |
| --- | --- |
| `--trigger end` | 触发点，单位为相对源起点的秒数；默认 `end` |
| `--pre-roll N` | 请求触发前 N 秒；不指定则从源起点恢复 |
| `-o, --output-dir` | 输出目录，默认 `./prerecover-output` |
| `--output-name` | 成片文件名，默认 `pre-event.mp4` |
| `--dry-run` | 只分析、校验并写报告 |
| `--force` | 覆盖已存在的同名成片 |
| `--json` | 将完整报告打印到标准输出 |

退出码：`0` 表示已导出或分析校验通过；`2` 表示参数/环境错误；
`3` 表示边界不完整、严格解码失败或导出失败，此时不会留下成片。

## 报告重点

- `source.video.first_keyframe`：首个被容器标记为关键帧的包。
- `source.video.first_presentation_packet`：首个呈现包，可判断缓冲区是否从 GOP 中间开始。
- `source.audio.first_audio_sample`：首个音频样本 PTS；PCM 源同时带 `nb_samples`。
- `selected_range`：最终可完整恢复的起止时间和解码锚点。
- `buffer_gap`：请求窗口与可恢复窗口之间的缺口，以及跳过的损坏关键帧。
- `decode_validation` / `output_validation`：源片段和成片的严格解码结果。

`black_frame_substitution` 固定为 `false`。工具没有使用补帧、黑场或静音填充；
解码失败只会产生 `status: "blocked"` 的报告。

## 测试

```bash
python3 -m unittest discover -v
```

集成测试会使用 FFmpeg 动态生成带 PCM 音频的临时媒体，不向仓库提交二进制文件。
