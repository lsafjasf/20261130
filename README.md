# 20261130 — conform_xcheck

跨部门 conform 报告分析器：把剪辑（EDL）、源素材（manifest）、音频
stems（QC）、字幕（SRT）、VFX 回套层（plates）归一化到同一条节目时间线，
构建跨部门事件图，按"首个分叉点"排序输出接口偏差。单部门报告全部通过
时，接口错误（帧率漂移、源素材越界、stem 短、字幕整体偏移、plate
handle 不足）依然会被检出。

## 用法

```bash
python3 -m conform_xcheck.cli fixtures --dot artifacts/event_graph.dot
python3 -m unittest discover -s tests -v
```

退出码：0 = 无接口偏差，1 = 发现偏差，2 = 缺少部门报告。

## 结构

- `conform_xcheck/model.py` — 统一时间线事件模型（有理数帧率/时码）
- `conform_xcheck/parsers.py` — 五部门报告解析器（EDL/JSON/SRT）
- `conform_xcheck/graph.py` — 跨部门事件图（uses / covers 边）
- `conform_xcheck/checks.py` — 接口契约检查与分叉点定位
- `conform_xcheck/report.py` — 首个分叉点 + 全量偏差列表渲染
- `fixtures/` — 单部门全通过、接口埋了 5 类错误的样例
- `artifacts/conform_report.txt` — 生成的 conform 报告
