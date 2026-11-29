# Punch-in Comp Tool（按字词 / 气口 / 交叉淡化的 comp 轨道）

配音导演对同一句台词做了多次 punch-in。监听延迟导致各 take 时间错位，
换气声和房间噪声又让硬拼接点出现相位跳变。本工具把整句拆成**字词段 +
气口段**，逐段人工选择来源 take，在气口内用等功率交叉淡化拼接，并对每条
take 做监听延迟补偿。

## 设计约束（硬性策略）

- **不做整句自动最佳 take 选择**。骨架里每个分段默认 `take=null`，必须由
  剪辑师逐段指派；若所有字词段来自同一条 take，`validate` 和 `render` 直接
  报错退出（除非显式打开 `policy.allow_single_take_line` 并写明理由）。
- 每次指派、边界移动、零交叉吸附都写入计划文件，来源与调整历史可追溯。
- 不做时间拉伸：每段 source 时长必须等于 timeline 时长，校验器强制检查。
- 交叉淡化由渲染器在相邻段共享边缘施加（默认 10 ms 等功率），编辑点落在
  气口内；边界可吸附到最近零交叉进一步消除 click。

## 目录结构

- `src/comp_tool/analysis.py` — 自适应气口/字词检测、零交叉、RMS 包络延迟估计
- `src/comp_tool/plan.py` — comp 计划数据模型、策略校验、可调整边界与历史
- `src/comp_tool/render.py` — 采样级渲染、延迟补偿、等功率交叉淡化、来源报告
- `src/comp_tool/scaffold.py` — 从参考 take 生成**未指派**分段骨架
- `src/comp_tool/cli.py` — 命令行入口
- `demo/` — 合成 take 生成器、人工指派脚本、连续性检查与一键复现脚本
- `tests/` — 11 个单元/端到端测试

## 快速开始

```bash
uv sync                      # 安装依赖（numpy / soundfile / pytest）
bash demo/run_demo.sh        # 一键复现完整流程
uv run pytest -q             # 运行测试
```

## 实际素材工作流

```bash
# 1. 分析每条 take 的字词与气口（阈值默认自适应，可用 --gap-db 覆盖）
uv run comp-tool analyze takes/*.wav --out analysis

# 2. 以一条 take 为时间参考生成分段骨架（全部未指派）
uv run comp-tool scaffold --line L01 --ref takes/take_a.wav \
  --takes takes/take_a.wav takes/take_b.wav takes/take_c.wav \
  --out comp/L01.plan.json --fade-ms 10

# 3. 估计并写入监听延迟（低置信度时拒绝写入，避免错误补偿）
uv run comp-tool latency --ref takes/take_a.wav --candidate takes/take_b.wav \
  --update-plan comp/L01.plan.json

# 4. 逐段人工指派，每段带决策备注
uv run comp-tool assign --plan comp/L01.plan.json --segment w01 \
  --take take_b --note "onset tightest after delay comp"

# 5. 在气口里调整编辑点，或吸附到零交叉（历史自动记录）
uv run comp-tool adjust --plan comp/L01.plan.json --segment w02 --edge start \
  --time 0.785 --reason "hide timbre change inside breath"
uv run comp-tool snap --plan comp/L01.plan.json --segment w03 --edge start

# 6. 策略校验后渲染，产出来源报告
uv run comp-tool validate --plan comp/L01.plan.json
uv run comp-tool render --plan comp/L01.plan.json \
  --out comp/L01.comp.wav --report comp/L01.report.json
```

## 计划与报告字段

计划文件 `*.plan.json`：

- `takes[].latency_seconds`：该 take 相对参考的监听延迟，渲染时按采样补偿
- `segments[]`：`id / kind(word|breath) / take / source_start,end /
  timeline_start,end / fade_in_ms / fade_out_ms / note / boundary_history`
- `boundary_history[]`：每次边界调整的边缘、原因、调整前数值与增量
- `policy.allow_single_take_line`：默认 `false`，禁止整句单一 take

报告 `*.report.json`：每段来源 take、补偿量、source/timeline 区间、淡化参数、
编辑点交叉淡化时长（含是否同 take）、调整次数，以及整轨峰值与削波标志。

## 演示结果

三条合成 take 分别带 0 / 18 / 31 ms 延迟，并在 take B 第 3 字词、take C 第 5
字词设置瑕疵。最终 comp 的 5 个字词来自全部三条 take；10 个编辑点的最大
样本差分与全句中位数之比均低于 6（阈值 8），无相位跳变，峰值 0.71 无削波。
