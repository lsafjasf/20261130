# shadetrack

多相机长访谈的自动曝光（AE）/ 自动白平衡（AWB）相对漂移估计与校正工具。
纯 Go 标准库实现，无任何第三方依赖。

## 解决的问题

四台同型号相机在长访谈中各自跑自动曝光和自动白平衡，画面随时间缓慢跑偏；
主机位本身也在漂移，不能当作唯一参考。`shadetrack` 同时利用三类锚点，在
相机之间建立一张约束图，用全局一致的方式估计每台相机随时间的相对 shading：

- **共享灰卡**：同一时刻多机位拍到的同一张灰卡，给出最强的跨相机三通道约束。
- **肤色**：同一张脸在多机位中的色差（R/G、B/G），只约束白平衡，不约束亮度
  （主光/补光比会真实改变肤色亮度）。
- **画面重叠区**：相邻机位视场重叠处的同一块内容，按重叠对建立匹配约束。

## 方法

1. 所有测量先解码到**线性场景光**（sRGB 输入自动做逆传递函数）。
2. 在线性光取对数，把乘性 shading 变成加性 log-gain，变量为
   `(相机, 时刻, R/G/B 通道)` 的统一网格。
3. 构建加权最小二乘约束：
   - 同时刻灰卡/重叠区：星型枢轴差分 `x_i - x_j = ln(v_i) - ln(v_j)`。
   - 灰卡跨时链：灰卡反射率恒定，同一相机对它的跨时读数差直接给出该相机
     漂移（全局光照变化是所有相机的共模，被 t0 基准吸收），让斜坡漂移可观测。
   - 肤色色差行：跨通道的 `(x_R - x_G)` 差分，只约束色度。
   - 时间先验：一阶/二阶差分，让稀疏、有缺口的锚点仍产生平滑曲线。
   - t0 硬基准：每台相机初始 log-gain 钉为 0。
4. **Huber IRLS** 鲁棒加权：残差尺度用 MAD 自适应估计，离群锚点自动降权。
5. 用 Jacobi 预条件共轭梯度（CG）解正规方程，无需矩阵库。

### 为什么不改变创意曝光

每台相机 t0 的增益被硬钉为零，校正曲线是估计漂移的**逆**。因此各机位之间
初始的静态曝光/白平衡差异（创意选择）原样保留，工具只抵消访谈过程中新增的
相对漂移。

## 输出产物

`solve` 在输出目录生成：

- `drift_timeline.csv`：逐相机逐时刻的 AE 漂移（stops）、AWB 红/蓝相对绿漂移
  （stops）、三通道 log-gain 与局部置信度。
- `corrections.json`：线性光 inverse-gain 校正曲线（随时间线性插值）。
- `luts/*.cube`：每台相机的关键帧 1D LUT（含软高光膝盖，防止过曝裁切生硬）。
- `report.html`：自包含 HTML 报告，内联 SVG 折线图，无外部资源。

## 安装与快速开始

```bash
go build ./cmd/shadetrack

# 一键生成带真值的四机位合成数据，求解并报告精度
go run ./cmd/shadetrack demo -out demo/
```

## 子命令

### `synth`：生成合成数据

```bash
go run ./cmd/shadetrack synth -out demo/ -times 25 -duration 3600 -seed 7 -gaps
```

产出 `measurements.json`（含噪声、锚点缺口和离群点）与 `truth.json`（真值）。

### `extract`：从视频帧提取观测

给定抽帧后的 PNG/JPEG 和 ROI 标注清单，测量灰卡/肤色/重叠区的线性均值：

```bash
go run ./cmd/shadetrack extract -manifest roi.json -base frames/ -out measurements.json
```

manifest 格式见 `examples/manifest.json`。肤色 ROI 会自动过肤色像素门限，
灰卡 ROI 会自动校验中性度。

### `solve`：估计漂移并产出校正

```bash
go run ./cmd/shadetrack solve -in measurements.json -out out/ -config config.json
```

`-config` 可选，默认参数见 `model.DefaultConfig`，示例见 `examples/config.json`。

### `verify`：对合成真值评分

```bash
go run ./cmd/shadetrack verify -in demo/measurements.json -truth demo/truth.json -out out/
```

## 测量文件格式

`measurements.json`：

```json
{
  "space": "linear",
  "cameras": ["cam0", "cam1", "cam2", "cam3"],
  "observations": [
    {
      "time": 300.0,
      "camera": "cam0",
      "kind": "gray",
      "anchorId": "card1",
      "r": 0.41, "g": 0.41, "b": 0.41,
      "std": 0.004,
      "nPixels": 520
    },
    {
      "time": 300.0,
      "camera": "cam1",
      "kind": "overlap",
      "anchorId": "edge01",
      "otherCamera": "cam0",
      "r": 0.30, "g": 0.45, "b": 0.20,
      "std": 0.01,
      "nPixels": 900
    }
  ]
}
```

- `kind` 为 `gray` / `skin` / `overlap`。
- 同一共享对象用相同 `anchorId` + `time` 关联不同相机的观测。
- `space` 为 `srgb` 时会自动线性化；`std` 是块内线性光标准差，用于加权。

## 测试

```bash
go test ./...
go vet ./...
```

无噪合成数据可近似精确恢复漂移；带噪 + 离群 + 缺口的四机位数据上，AE/AWB
误差通常在 0.1 stops 量级。
