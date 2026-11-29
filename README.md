# 20261130

Repository initialized for 20261130.

## 导播宏事务引擎

针对网络抖动下“切机位成功、音频跟随失败，留下错误画面/声音组合”的问题，
本项目把导播宏实现为**带依赖检查的事务**：要么所有步骤全部提交并通过读回
校验，要么把已发生的变更整体回滚到**最后一个完整场景**（画面与声音来源一致）。

### 事务语义

宏执行分三个阶段，见 `director/engine.py`：

1. **前置检查（Precheck，零副作用）**：校验步骤名唯一、`requires` 依赖指向
   更早的步骤、设备动作存在，并读回确认当前基线场景本身是完整的
   （`program == audio_source`）。任一不满足直接返回 `PRECHECK_FAILED`，
   不向设备发任何指令。
2. **按序执行 + 依赖门控**：每一步执行前检查其声明的前置步骤均已 `COMMITTED`，
   依赖不满足直接判失败；指令幂等，遇到 `jitter`/超时等瞬态故障按
   `max_attempts`（默认 3）有界重试；静默丢包（ACK 正常但状态未变）由
   **读回校验（read-back）** 捕获并重试。
3. **提交或回滚**：全部成功且整场景读回一致才提交，并更新“最后完整场景”；
   任一步失败则用幂等的 `restore` 恢复到最后完整场景（同样带重试和读回确认）。
   回滚本身也失败时返回 `ROLLBACK_FAILED`，明确提示人工接管，绝不假装恢复成功。

### 每一步执行结果

`MacroReport` 记录事务状态、执行前/后场景、失败原因，以及每个步骤的
状态（`COMMITTED` / `FAILED` / `COMPENSATED` / `SKIPPED`）、尝试次数、
说明和场景变化快照，可用 `director/reporter.py` 输出文本或 JSON。

### 运行

```bash
python3 demo.py                       # 四个场景的端到端演示
python3 -m unittest discover -s tests # 9 个测试，覆盖回滚/重试/前置检查
```

### 目录

- `director/models.py`：场景快照、步骤定义、步骤结果与事务报告
- `director/devices.py`：切换台抽象与可注入故障（抖动/静默丢包）的 mock
- `director/engine.py`：前置检查、依赖门控、有界重试、读回校验、回滚
- `director/reporter.py`：逐步执行结果的文本/JSON 渲染
- `macros/cut_camera2.json`：切 CAM2 + 音频跟随的声明式宏定义
- `tests/test_engine.py`：事务行为测试
