# 20261130

Repository initialized for 20261130.

## 工程快照：插件参数与隐藏状态的保存/恢复

`snapshot/` 实现快照引擎，修复“恢复后插件隐藏参数沿用当前会话、声音与保存时不同”的问题。

### 保存内容

每个插件在快照中保存三类数据（见 `snapshot/engine.py` 的 `PluginSnapshot`）：

- **可枚举参数**：通过 `enumerate_parameters()` + `get_parameter()` 逐项采集；
- **不可导出状态（隐藏状态）**：通过 `export_state()` 保存，例如噪声表、随机种子等不暴露为参数、却会改变声音的数据；
- **插件版本**：`plugin_version` 随快照持久化，恢复时先做版本兼容判定。

快照通过 `Snapshot.save(path)` / `Snapshot.load(path)` 序列化为 JSON。

### 恢复与逐项核验

`SnapshotEngine.restore()` 对每个插件按顺序核验，并生成 `RestoreReport`：

1. 插件必须存在，否则记 `missing`；
2. 版本必须兼容（默认要求精确匹配），不兼容时 fail-closed，不写入任何状态；
3. 每个参数先 `set_parameter` 再回读比对（浮点使用容差），不可枚举的参数记 `unknown`；
4. 隐藏状态先 `import_state`，再重新 `export_state`，逐项调用 `verify_state_entry` 核验；
5. 插件无法证明相等的条目必须返回 `CheckStatus.UNKNOWN`，未知状态、异常、不一致都不能算成功。

只有全部检查均为 `ok` 时 `RestoreReport.success` 才为 `True`。

### 接入自定义插件

继承 `snapshot.plugin.PluginBase`，实现参数枚举/读写、状态导入/导出；对无法按值比较的隐藏条目，重写 `verify_state_entry` 并在无法确认相等时返回 `CheckStatus.UNKNOWN`。参考 `snapshot/demo.py`。

### 运行测试与演示

```bash
python3 -m unittest discover -s tests
python3 examples/demo_restore.py
```
