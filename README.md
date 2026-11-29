# Signal Desk

多路输入健康状态演示：区分帧短缺口、路由查询超时和真实源离线，并通过状态滞回避免“全部 No Signal”式闪烁。

## 运行

```bash
npm start
```

打开 `http://localhost:4173`。页面内可按输入模拟刷新、路由超时、源离线和恢复。

## 规则

- 超过 `1s` 无新帧显示“刷新中”，保留末帧；新帧持续 `500ms` 后回到直播。
- 连续 `2` 次路由查询超时只进入“路由未知”，不累计离线证据，不关闭帧通道。
- 只有显式源离线响应才累计证据；`2` 次确认且持续 `2.5s` 后进入 `No Signal`。
- 恢复时清空旧画面，按新 `sessionId` 和路由 `headSequence` 重新开门；至少 `2` 个新帧、稳定 `1.5s` 后回到直播。

核心逻辑位于 `src/input-health.js`、`src/frame-gate.js` 和 `src/signal-controller.js`，UI 在 `src/app.js`。

## 验证

```bash
npm test
npm run check
```
