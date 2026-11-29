# horizoncal

用 200 Hz IMU roll 校准视频逐帧地平线。工具不要求 IMU 日志与首帧共同时钟或同时开始，而是根据两路信号中共同的真实 roll 运动估计时间偏移。丢帧按实际 PTS/scanout 时间处理，不会因为帧号连续而补造时间。

## 运行

```bash
go run ./cmd/horizoncal \
  --imu imu.csv \
  --frames frames.csv \
  --out calibration_report.json \
  --frames-out calibration_frames.csv
```

如果帧时间戳不是 scanout 时间，可提供逐帧曝光时长/读出延迟，或统一设置：

```bash
go run ./cmd/horizoncal --imu imu.csv --frames frames.csv \
  --exposure-delay-ms 8
```

测试：

```bash
go test ./...
```

## 输入

### IMU CSV

必需列：

```csv
timestamp_ns,roll_deg
1700000000000000000,1.234
1700000000005000000,1.241
```

也接受 `time_ns`、`time_s`、`timestamp` 等时间列别名。`timestamp`/`time_s` 按秒解析。200 Hz 对应相邻样本约 5 ms；样本按时间排序，重复时间戳会合并。

### 帧 CSV

最小列：

```csv
frame_index,pts_ns,horizon_deg
100,1700000001200000000,-0.42
101,1700000001233333333,-0.37
```

可选列：

- `scanout_ns`：该帧最后一行的读出时刻，优先级最高。
- `exposure_start_ns`：曝光起点，优先于 `pts_ns` 作为基准时间。
- `exposure_ns`、`readout_ns`：逐帧曝光时长和读出延迟。
- `frame_index`：用于识别连续丢帧；缺失时按行号编号。
- `horizon_deg`：从图像测得的地平线 roll，符号必须与 IMU roll 一致。

未提供 `scanout_ns` 时：

```text
scanout = base + exposure_delay + exposure_ns + readout_ns
base    = exposure_start_ns，若不存在则用 pts_ns
```

因此，如果 `pts_ns` 已经表示曝光开始，只需提供 `exposure_ns`；如果元数据中的 PTS 与实际曝光起点之间还有固定延迟，再使用 `--exposure-delay-ms`。若已经有准确的 scanout 时间戳，直接给 `scanout_ns`，不要重复加延迟。

`frame_index` 缺口或 PTS 间隔超过约 1.5 个标称帧周期时，会记为丢帧事件。工具只分析实际存在的帧。

## 时间映射

输出模型为：

```text
imu_ns = imu_at_video_anchor_ns
       + scale * (video_ns - video_anchor_ns)
```

`video_anchor_ns` 取第一帧实际 scanout 时间。估计步骤：

1. 对每帧求地平线角速度，对 IMU 求同一视频时间区间上的 roll 角速度。
2. 在完整重叠范围内粗搜时钟偏移，再用 0.5 ms 步长细化；同时惩罚仅有很小重叠的伪相关峰。
3. 默认 `scale = 1`。若明确需要处理独立晶振漂移，可加 `--max-clock-error-ppm 500`；只有前后两段都取得稳定相关峰时才应用斜率修正。
4. 对每个实际 scanout 时间线性插值 IMU roll。跨过 IMU 日志缺口时会保留 `imu_gap_ns`，不会把缺口悄悄填平。

这种方式只要求两路日志在内容上有共同运动，不要求任一端的首条记录等于 0，也不要求两个时钟同时启动。地平线必须包含足够角运动；纯静止素材无法仅凭信号确定时间偏移，工具会报错而不是猜成零。

## 漂移与真实摇镜

逐帧原始误差定义为：

```text
raw_error = imu_roll - horizon
```

校准把误差分成两部分：

```text
horizon_drift = 低频分量(raw_error)
real_motion   = 高频分量(horizon)
corrected_roll = imu_roll - horizon_drift
calibrated_error = corrected_roll - horizon
```

低频分量使用滑动窗口内的鲁棒中值和局部线性拟合（默认窗口 2 s）。因此快速真实摇镜、短时转向会保留在 `corrected_roll` 中；只有缓慢累积的 horizon drift 被移除。`--drift-window-ms` 应按素材的摇镜频率调整：窗口过短会把慢摇镜当漂移，窗口过长则漂移残留更多。

报告中的 `comparison.dominant_motion` 比较低频漂移 RMS 与高频真实运动 RMS。它是分类提示，不是对 yaw 摇镜的估计；仅有 roll 时无法从这两路数据中恢复纯 yaw 运动。

## 输出

`calibration_report.json` 的关键字段：

- `clock_mapping`：视频时钟到 IMU 时钟的仿射模型、运动相关性和有效覆盖比例。
- `frames.dropped_frames` / `frames.dropout_gaps`：由帧号或 PTS 检测到的丢帧总数与位置。
- `pre_calibration_error_deg`：校准前 `imu_roll - horizon` 的 RMSE、MAE、P95、最大绝对误差和 bias。
- `post_calibration_error_deg`：去除低频漂移后的同组误差。
- `horizon_drift_deg`：漂移的峰峰值、RMS、净变化和最大变化率。
- `real_motion_deg`：真实高频 roll 运动的峰峰值、RMS 和最大角速度。
- `comparison.rmse_improvement_pct`：RMSE 相对改善百分比。

`calibration_frames.csv` 每行对应一个真实视频帧，包含：

```text
scanout_ns -> scanout_imu_ns -> imu_roll_deg
horizon_deg, raw_error_deg, horizon_drift_deg,
corrected_roll_deg, calibrated_error_deg, real_motion_deg,
gap_before, dropped_before, imu_gap_ns, valid
```

日志外的帧保留在 CSV 中但 `valid=false`，不会参与误差统计。所有角度误差都按最短角差处理，允许 roll 跨过 ±180°。

## 参数

- `--exposure-delay-ms`：PTS/曝光起点到 scanout 的固定附加延迟，默认 0。
- `--drift-window-ms`：低频漂移窗口，默认 2000。
- `--coarse-step-ms`、`--fine-step-ms`：时钟偏移搜索步长，默认 20 ms / 0.5 ms。
- `--max-clock-error-ppm`：可选时钟斜率搜索上限；默认 0，即保持 `scale=1`。

不要同时把曝光延迟写进 `scanout_ns` 和 `--exposure-delay-ms`。如果数据提供的是绝对 Unix 纳秒，工具同样适用；绝对时间只用于保留原值，不会假定两路首样本相等。
