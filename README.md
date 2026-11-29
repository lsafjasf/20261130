# CUTLINE · 拟音 Spotting 工作台

按镜头拆条组织，但以“场次时间”维护画面动作、声音事件与片段边界的多对多关系。适合需要跨切点延续脚步、呼吸、门轴、底噪等声音的拟音与声音编辑流程。

## 运行

```bash
npm start
```

打开 `http://127.0.0.1:4173`。应用为原生 HTML/CSS/ES Modules，不需要安装运行时依赖。

```bash
npm test
```

## 功能

- **跨片段时间线**：同一条声音可跨越多个切点，时间线上保留绝对序列区间。
- **三组关系矩阵**：画面动作 ↔ 声音事件、画面动作 ↔ 片段边界、声音事件 ↔ 片段边界。
- **审查队列**：检测孤立动作、孤立事件、孤立切点、重复触发、无效区间、断链、未登记的跨切点和未实际跨切的切点关系。
- **重复合并**：识别同名同类且时间重叠、共享动作或起播点接近的事件；一键合并关系与时间区间。
- **Conform 表**：每个声音按片段拆成可回灌的 cue 行，包含序列时间码与片段内时间码。
- **可重放 JSON**：导出后重新导入可完整恢复时间线、关系、审查结果与 integrity 校验值。
- **本地持久化**：每次关系或表单修改自动保存到 `localStorage`。
- **键盘播放**：`Space` 播放/暂停，`←/→` 逐帧，`Shift + ←/→` 逐秒，`Home/End` 到序列首尾。

## 导出

`导出 → 可重放场景包 (JSON)` 包含：

```text
format / version / integrity
scene / clips / boundaries / actions / events
spotting[]  逐片段 conform 行
issues[]    审查快照
```

`导出 → Spotting 表 (CSV)` 字段：

```text
cue_id,event_id,scene_id,fps,event,category,clip_id,shot,
sequence_in,sequence_out,sequence_in_frame,sequence_out_frame,
clip_in,clip_out,clip_in_frame,clip_out_frame,duration,
duration_frames,action_ids,action_names,boundary_ids,
crossed_boundaries,layer,gain_db,notes,review_flags
```

CSV 同时保留 `HH:MM:SS:FF` 与原始帧号，并带 UTF-8 BOM，方便直接进入表格或 DAW 对位。

## 数据关系

关系以声音事件为主存储点：

- `event.actionIds[]`：一个声音事件触发于哪些画面动作。
- `event.boundaryIds[]`：声音显式登记跨过哪些片段边界。
- `action.boundaryIds[]`：动作与相邻切点的衔接关系。

三条关系均为多对多。导出的 spotting 行由事件区间和片段区间实时计算，不存储派生副本，避免关系与 cue 表不一致。
