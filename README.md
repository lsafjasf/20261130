# 现场监视器 overlay 烘焙审计（safeframeaudit）

判断现场监视器的安全框与中央标记是否被**烤进代理像素**。工具只依赖 Go
标准库，结论由三条独立证据通道共同给出，并强制与相机原始素材同帧比对，
避免把真实画面里本来就存在的线条（门框、墙面接缝、建筑边缘）误判为
overlay。

## 判定原理（三通道证据）

1. **边框稳定性（时间轴）**：在每个片段抽 3 帧以上（头/中/尾），统计
   overlay 颜色像素在帧间的 RGB 波动。监视器 overlay 固定在画面坐标上，
   底层场景运动时它纹丝不动；真实物体的线条会随镜头运动、对焦或压缩
   噪声变化。输出 `stable_fraction`、`motion_fraction`、`persistent_fraction`。
2. **像素颜色**：按监视器 overlay 的已知颜色（默认白色，可在清单里按
   片段指定红/绿等）与容差做掩码，再从掩码里识别直线段，组装成**对称
   内缩矩形**（安全框）或**穿过画面中心的对向短刻度**（中央标记）。
   散乱色块、噪声和短于阈值的线段不构成几何。
3. **录制元数据**：读取代理与原始素材的 `ffprobe` 侧车，比对编码
   （H.264/HEVC vs ProRes/RAW）、像素格式（8-bit 4:2:0 vs 10-bit 4:2:2）、
   色彩标签（Rec.709 vs Log/BT.2020）与分辨率。元数据只作**佐证**，
   不能单独定案。

### 防止误判真实线条的硬规则

- 代理上识别出的候选几何，必须在**同时间码的原始素材**上缺席，才可能
  判烘焙；原始同位置存在同色线条（掩码重叠率 ≥ `-min-overlap`）时按
  真实内容处理，判 `no_overlay`。
- 安全框要求四边镜像对称且横竖线段首尾相接；非对称的真实门框凑不出
  矩形，中央标记要求横竖短刻度都穿过画面正中心。
- 只有颜色像素、组不出几何时给 `candidate_pixels_form_no_recognized_geometry`，
  不判烘焙。
- 几何只在部分抽样帧出现（部分烘焙/中途开启监视器输出）判 `needs_review`，
  不武断归类。
- 没有原始素材可比对时，哪怕代理上的几何稳定且场景在运动，也只判
  `needs_review`，并附 `camera_original_unavailable`。

## 三级结论

| 结论 | 含义 |
|---|---|
| `overlay_baked` | 代理存在稳定、颜色匹配的 overlay 几何，且原始同帧缺席 |
| `no_overlay` | 未发现烘焙；真实线条已在原始素材上得到解释 |
| `needs_review` | 证据不足（无原始、抽样太少、间歇出现、解码失败），交人工 |

## 用法

```sh
# 1. 采集同时间码抽帧与 ffprobe 侧车（至少头/中/尾三个时间码）
./scripts/extract-frames.sh work/A001C002 00:00:01 00:00:05 00:00:09 \
    -- /cards/proxy/A001C002_proxy.mov /cards/original/A001C002.mov

# 2. 编辑清单（见 examples/manifest.json 的字段结构）

# 3. 审计
go run ./cmd/safeframeaudit -manifest manifest.json -format text
go run ./cmd/safeframeaudit -manifest manifest.json -format json > report.json
go run ./cmd/safeframeaudit -manifest manifest.json -list   # 只输出受影响片段 ID
```

发现 `overlay_baked` 时退出码为 1，可直接接 CI 门禁；清单或参数错误
退出码为 2。

### 可调参数

`-color-tolerance`、`-stability-tolerance`、`-min-stable`、
`-min-persistent`、`-min-motion`、`-min-line-pixels`、`-min-overlap`、
`-min-samples`。默认值偏保守，证据不足时倾向 `needs_review` 而非误报。

## 合成示例

工作区没有挂载真实媒体，仓库自带夹具生成器，覆盖烘焙、干净、真实线条
假阳性、部分烘焙、缺原始五类场景：

```sh
go run ./examples/generate -out examples
go run ./cmd/safeframeaudit -manifest examples/manifest.json
go test ./...
```

## 可靠的代理重生成

烘焙不可逆，不能在旧代理上擦线或反向处理。唯一可靠路径是从相机原始
素材重新转码，见 `scripts/regen-proxies.sh`：纯缩放、无裁切/无 overlay/
无 LUT 烤入，转完后重跑本审计确认全部 `no_overlay` 再回连时间线。
