import { InputSignalController } from "./signal-controller.js";
import { Phase, RouteState } from "./input-health.js";

const SOURCES = [
  {
    id: "cam-main",
    code: "CAM 01",
    name: "主机位",
    scene: "Main Stage",
    accent: "#91f2c7",
    hue: 151,
  },
  {
    id: "cam-left",
    code: "CAM 02",
    name: "左侧机位",
    scene: "Stage Left",
    accent: "#8dc8ff",
    hue: 206,
  },
  {
    id: "cam-guest",
    code: "CAM 03",
    name: "嘉宾席",
    scene: "Guest Table",
    accent: "#f5c56f",
    hue: 37,
  },
  {
    id: "cam-wide",
    code: "CAM 04",
    name: "全景机位",
    scene: "Wide Room",
    accent: "#d3a6ff",
    hue: 274,
  },
];

const PHASE_META = {
  [Phase.CONNECTING]: {
    label: "连接中",
    tone: "neutral",
    short: "WAIT",
  },
  [Phase.LIVE]: { label: "直播", tone: "live", short: "LIVE" },
  [Phase.REFRESHING]: {
    label: "刷新中",
    tone: "warn",
    short: "REFRESH",
  },
  [Phase.ROUTE_TIMEOUT]: {
    label: "路由未知",
    tone: "route",
    short: "ROUTE",
  },
  [Phase.OFFLINE]: {
    label: "No Signal",
    tone: "offline",
    short: "OFFLINE",
  },
  [Phase.RECOVERING]: {
    label: "恢复校验",
    tone: "recover",
    short: "CHECK",
  },
};

const phaseCounters = new Map();
const sourceRuntimes = [];
let toastCounter = 0;

function formatClock(date = new Date()) {
  return new Intl.DateTimeFormat("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  }).format(date);
}

function seconds(value) {
  if (value === null || value === undefined) return "—";
  return `${(value / 1_000).toFixed(1)}s`;
}

function delay(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

class DemoSource {
  constructor(meta, index) {
    this.meta = meta;
    this.online = true;
    this.routeMode = "ok";
    this.pausedUntil = 0;
    this.sessionGeneration = 1;
    this.sessionId = `${meta.id}:session-${this.sessionGeneration}`;
    this.sequence = 1_000 + index * 1_000;
    this.lastRouteCheck = 0;
    this.lastFramePaint = 0;
    this.view = null;
    this.controller = null;
  }

  async route() {
    if (this.routeMode === "timeout") {
      await delay(5_000);
      return { status: "timeout" };
    }
    if (!this.online || this.routeMode === "offline") {
      return { status: "offline", reason: "source-unavailable" };
    }
    return {
      status: "online",
      sessionId: this.sessionId,
      headSequence: this.sequence,
    };
  }

  advance(now) {
    if (
      this.online &&
      now >= this.pausedUntil &&
      this.controller.gate.open &&
      now - this.lastFramePaint >= 90
    ) {
      this.sequence += 1;
      this.controller.receiveFrame({
        sessionId: this.sessionId,
        sequence: this.sequence,
        capturedAt: now,
        receivedAt: now,
      });
      this.lastFramePaint = now;
    }
  }

  async checkRoute(force = false) {
    const now = performance.now();
    if (!force && now - this.lastRouteCheck < 1_350) return;
    this.lastRouteCheck = now;
    await this.controller.checkRoute();
  }

  simulateRefresh(durationMs = 2_600) {
    this.pausedUntil = performance.now() + durationMs;
  }

  simulateRouteTimeout() {
    this.routeMode = "timeout";
    this.checkRoute(true);
    setTimeout(() => {
      if (this.routeMode === "timeout") {
        this.routeMode = "ok";
      }
    }, 6_000);
  }

  takeOffline() {
    this.online = false;
    this.routeMode = "offline";
    this.pausedUntil = Infinity;
    this.checkRoute(true);
  }

  recover() {
    this.online = true;
    this.routeMode = "ok";
    this.pausedUntil = 0;
    this.sessionGeneration += 1;
    this.sessionId = `${this.meta.id}:session-${this.sessionGeneration}`;
    this.sequence = 0;
    this.lastFramePaint = 0;
    this.checkRoute(true);
  }

  attach(view, controller) {
    this.view = view;
    this.controller = controller;
  }
}

function cardTemplate(meta) {
  return `
    <div class="preview-shell">
      <canvas width="640" height="360" aria-label="${meta.name} 预览"></canvas>
      <div class="preview-grid" aria-hidden="true"></div>
      <div class="preview-scan" aria-hidden="true"></div>
      <div class="preview-topline">
        <span class="source-code">${meta.code}</span>
        <span class="signal-bars" aria-hidden="true"><i></i><i></i><i></i><i></i></span>
      </div>
      <div class="preview-empty">
        <span class="empty-mark" aria-hidden="true"></span>
        <strong class="empty-title">NO SIGNAL</strong>
        <span class="empty-copy">等待源重新上线</span>
      </div>
      <div class="preview-hold">
        <span class="hold-dot"></span>
        <span class="hold-copy">保留末帧</span>
      </div>
      <div class="preview-bottomline">
        <span class="preview-scene">${meta.scene}</span>
        <span class="preview-timecode">--:--:--:--</span>
      </div>
    </div>
    <div class="card-body">
      <div class="card-title-row">
        <div>
          <p class="card-kicker">${meta.code} · INPUT</p>
          <h3>${meta.name}</h3>
        </div>
        <span class="phase-badge">
          <i class="phase-dot"></i>
          <span class="phase-label">连接中</span>
        </span>
      </div>
      <div class="diagnostic">
        <span class="diag-icon" aria-hidden="true"></span>
        <span class="diag-copy">等待首帧与路由确认</span>
      </div>
      <div class="metrics">
        <div class="metric">
          <span>FRAME GAP</span>
          <strong class="metric-gap">—</strong>
        </div>
        <div class="metric">
          <span>ROUTE</span>
          <strong class="metric-route">UNKNOWN</strong>
        </div>
        <div class="metric">
          <span>OFFLINE EVIDENCE</span>
          <strong class="metric-evidence">0 / 2</strong>
        </div>
      </div>
      <div class="card-actions">
        <button type="button" data-action="refresh">刷新</button>
        <button type="button" data-action="route">路由超时</button>
        <button type="button" data-action="offline" class="source-action">源离线</button>
      </div>
    </div>
  `;
}

function makeView(meta) {
  const article = document.createElement("article");
  article.className = "input-card";
  article.dataset.phase = Phase.CONNECTING;
  article.style.setProperty("--accent", meta.accent);
  article.style.setProperty("--hue", String(meta.hue));
  article.innerHTML = cardTemplate(meta);

  const canvas = article.querySelector("canvas");
  const context = canvas.getContext("2d");
  const view = {
    meta,
    article,
    canvas,
    context,
    previousPhase: Phase.CONNECTING,
    paintedSessionId: null,
    paintedSequence: -1,
    emptyTitle: article.querySelector(".empty-title"),
    emptyCopy: article.querySelector(".empty-copy"),
    phaseLabel: article.querySelector(".phase-label"),
    diagCopy: article.querySelector(".diag-copy"),
    metricGap: article.querySelector(".metric-gap"),
    metricRoute: article.querySelector(".metric-route"),
    metricEvidence: article.querySelector(".metric-evidence"),
    timecode: article.querySelector(".preview-timecode"),
    sourceAction: article.querySelector(".source-action"),
    clear() {
      context.clearRect(0, 0, canvas.width, canvas.height);
      const gradient = context.createLinearGradient(
        0,
        0,
        canvas.width,
        canvas.height,
      );
      gradient.addColorStop(0, "#0b1013");
      gradient.addColorStop(1, "#050708");
      context.fillStyle = gradient;
      context.fillRect(0, 0, canvas.width, canvas.height);
      this.timecode.textContent = "--:--:--:--";
    },
    paint(frame) {
      if (
        frame.sessionId === this.paintedSessionId &&
        frame.sequence <= this.paintedSequence
      ) {
        return;
      }
      if (frame.sessionId !== this.paintedSessionId) {
        this.paintedSessionId = frame.sessionId;
        this.paintedSequence = -1;
      }
      this.paintedSequence = frame.sequence;
      drawSyntheticFrame(context, meta, frame);
      this.timecode.textContent = timecodeFor(frame.sequence);
    },
    update(snapshot) {
      const phaseMeta =
        PHASE_META[snapshot.phase] ?? PHASE_META[Phase.CONNECTING];
      article.dataset.phase = snapshot.phase;
      this.phaseLabel.textContent = phaseMeta.label;
      this.diagCopy.textContent = diagnosticFor(snapshot);
      this.metricGap.textContent =
        snapshot.frameGapMs === null ? "—" : seconds(snapshot.frameGapMs);
      this.metricRoute.textContent = routeLabel(snapshot);
      this.metricEvidence.textContent =
        `${Math.min(snapshot.offlineConfirmations, 2)} / 2`;
      this.sourceAction.textContent =
        snapshot.phase === Phase.OFFLINE ? "恢复源" : "源离线";
      this.sourceAction.dataset.mode =
        snapshot.phase === Phase.OFFLINE ? "recover" : "offline";

      if (
        snapshot.phase === Phase.OFFLINE &&
        this.previousPhase !== Phase.OFFLINE
      ) {
        this.clear();
      }
      if (
        snapshot.phase === Phase.RECOVERING &&
        this.previousPhase !== Phase.RECOVERING
      ) {
        this.clear();
      }
      if (snapshot.phase === Phase.CONNECTING) {
        this.clear();
      }

      this.emptyTitle.textContent =
        snapshot.phase === Phase.RECOVERING ? "REBUILDING" : "NO SIGNAL";
      this.emptyCopy.textContent =
        snapshot.phase === Phase.RECOVERING
          ? "会话已重置，等待新帧校验"
          : "等待源重新上线";
      this.previousPhase = snapshot.phase;

      if (snapshot.lastRejection) {
        article.dataset.rejected = "true";
        setTimeout(() => {
          delete article.dataset.rejected;
        }, 300);
      }
    },
  };

  view.clear();
  return view;
}

function timecodeFor(sequence) {
  const frames = String(sequence % 24).padStart(2, "0");
  const totalSeconds = Math.floor(sequence / 24);
  const sec = String(totalSeconds % 60).padStart(2, "0");
  const min = String(Math.floor(totalSeconds / 60) % 60).padStart(2, "0");
  return `00:${min}:${sec}:${frames}`;
}

function drawSyntheticFrame(context, meta, frame) {
  const { width, height } = context.canvas;
  const seq = frame.sequence;
  const gradient = context.createLinearGradient(0, 0, width, height);
  gradient.addColorStop(0, `hsl(${meta.hue} 30% 15%)`);
  gradient.addColorStop(0.55, `hsl(${(meta.hue + 24) % 360} 22% 8%)`);
  gradient.addColorStop(1, "#070a0c");
  context.fillStyle = gradient;
  context.fillRect(0, 0, width, height);

  context.save();
  context.translate(width / 2, height / 2);
  for (let i = 0; i < 5; i += 1) {
    const angle = seq * 0.014 + i * 1.17;
    const radius = 72 + i * 34 + Math.sin(seq * 0.03 + i) * 18;
    const x = Math.cos(angle) * radius * 1.7;
    const y = Math.sin(angle * 0.8) * radius * 0.75;
    const size = 24 + i * 9;
    context.beginPath();
    context.arc(x, y, size, 0, Math.PI * 2);
    context.fillStyle =
      `hsla(${meta.hue + i * 8} 80% 70% / ${0.04 + i * 0.015})`;
    context.fill();
  }
  context.restore();

  context.strokeStyle = "rgba(255,255,255,.06)";
  context.lineWidth = 1;
  for (let x = 0; x < width; x += 80) {
    context.beginPath();
    context.moveTo(x, 0);
    context.lineTo(x, height);
    context.stroke();
  }
  for (let y = 0; y < height; y += 60) {
    context.beginPath();
    context.moveTo(0, y);
    context.lineTo(width, y);
    context.stroke();
  }

  const sweep = ((seq * 13) % (width + 180)) - 90;
  const sweepGradient = context.createLinearGradient(
    sweep - 90,
    0,
    sweep + 90,
    0,
  );
  sweepGradient.addColorStop(0, "transparent");
  sweepGradient.addColorStop(0.5, `hsla(${meta.hue} 80% 70% / .11)`);
  sweepGradient.addColorStop(1, "transparent");
  context.fillStyle = sweepGradient;
  context.fillRect(sweep - 90, 0, 180, height);

  context.fillStyle = "rgba(255,255,255,.84)";
  context.font = "600 24px ui-monospace, SFMono-Regular, Menlo, monospace";
  context.fillText(meta.code, 30, 48);
  context.fillStyle = `hsla(${meta.hue} 80% 72% / .9)`;
  context.font = "500 15px ui-monospace, SFMono-Regular, Menlo, monospace";
  context.fillText(`FRAME ${String(seq).padStart(6, "0")}`, 30, height - 32);

  context.fillStyle = "rgba(255,255,255,.48)";
  context.font = "500 14px ui-monospace, SFMono-Regular, Menlo, monospace";
  context.textAlign = "right";
  context.fillText(meta.scene.toUpperCase(), width - 30, height - 32);
  context.textAlign = "start";
}

function diagnosticFor(snapshot) {
  switch (snapshot.phase) {
    case Phase.LIVE:
      return `新帧持续到达 · ${seconds(snapshot.frameGapMs)} 帧间隔`;
    case Phase.REFRESHING:
      if (snapshot.offlineConfirmations > 0) {
        return `离线证据 ${snapshot.offlineConfirmations}/2 · 暂不判死`;
      }
      return `末帧保持 · ${seconds(snapshot.frameGapMs)} 无新帧`;
    case Phase.ROUTE_TIMEOUT:
      return `连续 ${snapshot.consecutiveRouteTimeouts} 次路由超时 · 保留帧通道`;
    case Phase.OFFLINE:
      return `源离线已确认 · ${snapshot.offlineConfirmations} 次响应`;
    case Phase.RECOVERING:
      return `新会话验收 ${snapshot.recoveryFrameCount}/2 帧 · 稳定期 1.5s`;
    default:
      return "等待首帧与路由确认";
  }
}

function routeLabel(snapshot) {
  if (snapshot.routeState === RouteState.TIMEOUT) {
    return `TIMEOUT ×${snapshot.consecutiveRouteTimeouts}`;
  }
  if (snapshot.routeState === RouteState.OFFLINE) {
    return "OFFLINE";
  }
  if (snapshot.routeState === RouteState.OK) {
    return "HEALTHY";
  }
  return "UNKNOWN";
}

function showToast(title, copy, tone = "neutral") {
  const host = document.querySelector("#toasts");
  const toast = document.createElement("div");
  toast.className = `toast ${tone}`;
  toast.style.setProperty("--toast-index", String(toastCounter++));
  toast.innerHTML = `<strong>${title}</strong><span>${copy}</span>`;
  host.append(toast);
  setTimeout(() => toast.remove(), 4_200);
}

function updateSummary() {
  phaseCounters.clear();
  for (const runtime of sourceRuntimes) {
    const phase = runtime.controller.snapshot().phase;
    phaseCounters.set(phase, (phaseCounters.get(phase) ?? 0) + 1);
  }
  document.querySelector("#stat-live").textContent =
    String(phaseCounters.get(Phase.LIVE) ?? 0);
  document.querySelector("#stat-refreshing").textContent =
    String(phaseCounters.get(Phase.REFRESHING) ?? 0);
  document.querySelector("#stat-route").textContent =
    String(phaseCounters.get(Phase.ROUTE_TIMEOUT) ?? 0);
  document.querySelector("#stat-offline").textContent =
    String(phaseCounters.get(Phase.OFFLINE) ?? 0);
  document.querySelector("#stat-recovering").textContent =
    String(phaseCounters.get(Phase.RECOVERING) ?? 0);
}

function wireSourceActions(view, source) {
  view.article.addEventListener("click", (event) => {
    const button = event.target.closest("button[data-action]");
    if (!button) return;
    const action = button.dataset.action;

    if (action === "refresh") {
      source.simulateRefresh();
      showToast(
        `${source.meta.code} 短暂刷新`,
        "帧缺口先保持末帧，不会直接进入 No Signal。",
        "warn",
      );
      return;
    }
    if (action === "route") {
      source.simulateRouteTimeout();
      showToast(
        `${source.meta.code} 路由查询超时`,
        "控制面状态变为未知，已有帧通道保持打开。",
        "route",
      );
      return;
    }
    if (action === "offline") {
      if (button.dataset.mode === "recover") {
        source.recover();
        showToast(
          `${source.meta.code} 开始恢复`,
          "旧会话关闭；新帧通过会话与序号水位后才会显示。",
          "recover",
        );
      } else {
        source.takeOffline();
        showToast(
          `${source.meta.code} 源离线`,
          "需要 2 次显式离线确认并持续 2.5s 才显示 No Signal。",
          "offline",
        );
      }
    }
  });
}

const grid = document.querySelector("#input-grid");

SOURCES.forEach((meta, index) => {
  const source = new DemoSource(meta, index);
  const view = makeView(meta);
  grid.append(view.article);

  const controller = new InputSignalController({
    id: meta.id,
    route: () => source.route(),
    now: () => performance.now(),
    routeTimeoutMs: 1_200,
    timing: {
      shortGapMs: 1_000,
      liveStableMs: 500,
      offlineConfirmations: 2,
      offlineEnterMs: 2_500,
      routeTimeoutConfirmations: 2,
      recoveryFrames: 2,
      recoveryStableMs: 1_500,
    },
    onChange: (snapshot) => view.update(snapshot),
    onFrame: (frame) => view.paint(frame),
  });

  source.attach(view, controller);
  wireSourceActions(view, source);
  sourceRuntimes.push({ source, view, controller });
});

document.querySelector("#simulate-refresh").addEventListener("click", () => {
  for (const { source } of sourceRuntimes) {
    if (source.online) source.simulateRefresh(3_200);
  }
  showToast(
    "全部输入短暂刷新",
    "1s 后进入“刷新中”并持续保留末帧，恢复后经过 500ms 稳定期。",
    "warn",
  );
});

document.querySelector("#simulate-route").addEventListener("click", () => {
  for (const { source } of sourceRuntimes) {
    source.simulateRouteTimeout();
  }
  showToast(
    "控制面查询超时",
    "路由未知不会计入源离线证据，也不会关闭已有画面。",
    "route",
  );
});

document.querySelector("#recover-all").addEventListener("click", () => {
  for (const { source } of sourceRuntimes) {
    source.recover();
  }
  showToast(
    "全部重建会话",
    "旧画面已清空，等待新帧、序号水位和稳定期同时通过。",
    "recover",
  );
});

const clockNode = document.querySelector("#system-clock");
let lastTick = -Infinity;
let lastClockUpdate = -Infinity;

function animationLoop(now) {
  if (now - lastClockUpdate > 500) {
    clockNode.textContent = formatClock();
    lastClockUpdate = now;
  }

  if (now - lastTick >= 80) {
    lastTick = now;
    for (const { source, controller } of sourceRuntimes) {
      source.advance(now);
      source.checkRoute();
      controller.tick(now);
    }
    updateSummary();
  }

  requestAnimationFrame(animationLoop);
}

requestAnimationFrame(animationLoop);
setTimeout(() => {
  for (const { source } of sourceRuntimes) {
    source.checkRoute(true);
  }
}, 120);
