import {
  DRIFT_POLICY,
  HOST_PROFILES,
  STAGES,
  createSeededSamples,
  deriveCompensation,
  driftFromSamples,
  driftReason,
  formatMs,
  summarizeStages,
  totalDelay,
  totalSpread,
} from "./src/model.js";

const STAGE_COLORS = [
  "#78e8df",
  "#8fd6ff",
  "#8ba5ff",
  "#c19dff",
  "#8fb6ff",
  "#f0c66d",
  "#c6f66f",
];

const INITIAL_OFFSETS = [-0.42, -0.31, -0.18, -0.07, 0.07, 0.18, 0.31, 0.42];
const MEASURE_DELAY = 180;

const state = {
  hostId: HOST_PROFILES[0].id,
  stages: [],
  stageSamples: {},
  baselineMs: 0,
  spreadMs: 0,
  driftSamples: [],
  drift: { state: "stable", deltaMs: 0, rateMsPerSec: 0, currentMs: 0 },
  compensation: null,
  applied: true,
  invalid: false,
  measuring: false,
  driftBias: 0,
  events: [],
  eventId: 0,
};

const elements = {
  masterClock: document.querySelector("#masterClock"),
  measureButton: document.querySelector("#measureButton"),
  measureLabel: document.querySelector("#measureLabel"),
  measureHint: document.querySelector("#measureHint"),
  hostList: document.querySelector("#hostList"),
  stageTrack: document.querySelector("#stageTrack"),
  totalDelay: document.querySelector("#totalDelay"),
  totalSpread: document.querySelector("#totalSpread"),
  hostLead: document.querySelector("#hostLead"),
  hostSource: document.querySelector("#hostSource"),
  summarySamples: document.querySelector("#summarySamples"),
  summarySpread: document.querySelector("#summarySpread"),
  summaryLead: document.querySelector("#summaryLead"),
  reactionDots: document.querySelector("#reactionDots"),
  summaryLongest: document.querySelector("#summaryLongest"),
  driftValue: document.querySelector("#driftValue"),
  driftTrend: document.querySelector("#driftTrend"),
  confidenceValue: document.querySelector("#confidenceValue"),
  sampleValue: document.querySelector("#sampleValue"),
  rulerEnd: document.querySelector("#rulerEnd"),
  lockCard: document.querySelector("#lockCard"),
  lockGlyph: document.querySelector("#lockGlyph"),
  lockTitle: document.querySelector("#lockTitle"),
  lockCode: document.querySelector("#lockCode"),
  lockMeter: document.querySelector("#lockMeter"),
  lockSub: document.querySelector("#lockSub"),
  invalidBanner: document.querySelector("#invalidBanner"),
  invalidReason: document.querySelector("#invalidReason"),
  bannerRemediate: document.querySelector("#bannerRemediate"),
  dashboard: document.querySelector(".dashboard"),
  driftChart: document.querySelector("#driftChart"),
  chartNow: document.querySelector("#chartNow"),
  guardState: document.querySelector("#guardState"),
  guardNote: document.querySelector("#guardNote"),
  injectDrift: document.querySelector("#injectDrift"),
  eventList: document.querySelector("#eventList"),
  eventCount: document.querySelector("#eventCount"),
  compensationPanel: document.querySelector(".compensation-panel"),
  compSeal: document.querySelector("#compSeal"),
  compAvatar: document.querySelector("#compAvatar"),
  compHostName: document.querySelector("#compHostName"),
  compHostRole: document.querySelector("#compHostRole"),
  hostState: document.querySelector("#hostState"),
  compValue: document.querySelector("#compValue"),
  compCode: document.querySelector("#compCode"),
  compStamp: document.querySelector("#compStamp"),
  formulaPath: document.querySelector("#formulaPath"),
  formulaLead: document.querySelector("#formulaLead"),
  formulaTrim: document.querySelector("#formulaTrim"),
  formulaTotal: document.querySelector("#formulaTotal"),
  formulaPrecision: document.querySelector("#formulaPrecision"),
  alignmentLabel: document.querySelector("#alignmentLabel"),
  returnTick: document.querySelector("#returnTick"),
  alignmentFill: document.querySelector("#alignmentFill"),
  returnFoot: document.querySelector("#returnFoot"),
  applyBlock: document.querySelector("#applyBlock"),
  applyState: document.querySelector("#applyState"),
  applySwitch: document.querySelector("#applySwitch"),
  guardCard: document.querySelector("#guardCard"),
  guardBadge: document.querySelector("#guardBadge"),
  guardNeedle: document.querySelector("#guardNeedle"),
  guardText: document.querySelector("#guardText"),
  listenButton: document.querySelector("#listenButton"),
  issueButton: document.querySelector("#issueButton"),
  showRaw: document.querySelector("#showRaw"),
  toast: document.querySelector("#toast"),
};

function currentHost() {
  return HOST_PROFILES.find((host) => host.id === state.hostId) ?? HOST_PROFILES[0];
}

function pad(value) {
  return String(value).padStart(2, "0");
}

function timeString(date = new Date()) {
  return `${pad(date.getHours())}:${pad(date.getMinutes())}:${pad(date.getSeconds())}`;
}

function signed(value, digits = 1) {
  const rounded = Number(value).toFixed(digits);
  return Number(rounded) > 0 ? `+${rounded}` : rounded;
}

function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

function buildInitialSamples() {
  return Object.fromEntries(
    STAGES.map((stage) => [
      stage.id,
      INITIAL_OFFSETS.map((offset) =>
        Number((stage.baselineMs + offset * stage.jitterMs).toFixed(1)),
      ),
    ]),
  );
}

function buildMeasuredSamples() {
  const noisePattern = [-0.36, 0.24, -0.11, 0.43, -0.28, 0.08, 0.31, -0.19];
  return Object.fromEntries(
    STAGES.map((stage) => [
      stage.id,
      noisePattern.map((offset) => {
        const jitter = (Math.random() - 0.5) * stage.jitterMs * 0.45;
        return Number((stage.baselineMs + offset * stage.jitterMs + jitter).toFixed(1));
      }),
    ]),
  );
}

function addEvent(text, tone = "good") {
  state.eventId += 1;
  state.events.unshift({
    id: state.eventId,
    time: timeString(),
    text,
    tone,
  });
  state.events = state.events.slice(0, 6);
}

function measureConfidence() {
  return clamp(100 - state.spreadMs * 0.14, 72, 99.2);
}

function compensationValue() {
  return state.compensation?.compensationMs ?? 0;
}

function updateMasterClock() {
  const now = new Date();
  const frames = Math.floor((now.getMilliseconds() / 1000) * 25);
  elements.masterClock.textContent = `${timeString(now)}:${pad(frames)}`;
}

function renderHosts() {
  elements.hostList.innerHTML = HOST_PROFILES.map((host) => {
    const selected = host.id === state.hostId;
    return `
      <button
        class="host-option${selected ? " is-selected" : ""}"
        type="button"
        data-host="${host.id}"
        aria-pressed="${selected}"
      >
        <span class="host-avatar">${host.initials}</span>
        <span class="host-option-copy">
          <strong>${host.name}</strong>
          <small>${host.role}</small>
        </span>
        <span class="host-lead">${signed(host.leadMs, 0)} ms</span>
      </button>
    `;
  }).join("");
}

function sparkMarkup(stageIndex, stage) {
  const pattern = [34, 49, 29, 62, 42, 75, 48, 57, 38, 68, 46, 53];
  return pattern
    .map((height, index) => {
      const shift = (stageIndex * 2 + index) % pattern.length;
      const adjusted = clamp(pattern[shift] + stage.spreadMs * 0.45, 15, 92);
      return `<i style="--h:${adjusted.toFixed(0)}%"></i>`;
    })
    .join("");
}

function renderStages() {
  const total = totalDelay(state.stages) || 1;
  elements.stageTrack.innerHTML = state.stages
    .map((stage, index) => {
      const confidenceClass =
        stage.confidence === "HIGH"
          ? ""
          : stage.confidence === "MED"
            ? " med"
            : " low";
      const share = clamp(stage.measuredMs / total, 0.04, 0.34);
      return `
        <article
          class="stage"
          data-stage="${stage.id}"
          style="--stage-color:${STAGE_COLORS[index]};--share:${share.toFixed(3)}"
        >
          <div class="stage-top">
            <span class="stage-code">${stage.code}</span>
            <span class="stage-index">0${index + 1}</span>
          </div>
          <div class="stage-name">${stage.name}</div>
          <div class="stage-detail">${stage.detail}</div>
          <div class="stage-value">
            <strong>${stage.measuredMs.toFixed(1)}</strong><span>ms</span>
          </div>
          <div class="stage-meta">
            <span>± ${stage.spreadMs.toFixed(1)}</span>
            <span class="stage-conf${confidenceClass}"><i></i>${stage.confidence}</span>
          </div>
          <div class="stage-spark" aria-hidden="true">${sparkMarkup(index, stage)}</div>
        </article>
      `;
    })
    .join("");
}

function renderMetrics() {
  const host = currentHost();
  const sampleCount = Object.values(state.stageSamples).reduce(
    (sum, samples) => sum + samples.length,
    0,
  );
  elements.totalDelay.textContent = state.baselineMs.toFixed(1);
  elements.totalSpread.textContent = `σ ${state.spreadMs.toFixed(1)} ms`;
  elements.hostLead.textContent = signed(host.leadMs, 0);
  elements.hostSource.textContent = `${host.reactions.length} 次口令反应`;
  elements.driftValue.textContent = signed(state.drift.deltaMs);
  elements.confidenceValue.textContent = measureConfidence().toFixed(1);
  elements.sampleValue.textContent = `${sampleCount} SAMPLES`;
  elements.rulerEnd.textContent = `${state.baselineMs.toFixed(1)} ms`;

  const driftClass = state.invalid
    ? "bad"
    : state.drift.state === "warning"
      ? "warn"
      : "good";
  elements.driftTrend.className = `trend ${driftClass}`;
  elements.driftTrend.textContent = state.invalid
    ? "VOID"
    : state.drift.state === "warning"
      ? "NEAR LIMIT"
      : "IN GUARD";
}

function renderCalibrationSummary() {
  const host = currentHost();
  const samples = Object.values(state.stageSamples).reduce(
    (sum, values) => sum + values.length,
    0,
  );
  const longest = state.stages.reduce(
    (current, stage) => (stage.measuredMs > current.measuredMs ? stage : current),
    state.stages[0],
  );
  elements.summarySamples.textContent = String(samples);
  elements.summarySpread.textContent = `± ${state.spreadMs.toFixed(1)}`;
  elements.summaryLead.textContent = `${signed(host.leadMs, 0)} ms · ${
    host.leadMs >= 0 ? "提前" : "滞后"
  }`;
  elements.summaryLongest.textContent = `${longest.code} · ${longest.measuredMs.toFixed(1)} ms`;
  elements.reactionDots.innerHTML = host.reactions
    .map((reaction, index) => {
      const left = clamp(50 + reaction * (50 / 90), 3, 97);
      return `<i style="left:${left.toFixed(1)}%;--i:${index}"></i>`;
    })
    .join("");
}

function renderLock() {
  const isInvalid = state.invalid;
  const isWarning = !isInvalid && state.drift.state === "warning";
  elements.lockGlyph.textContent = isInvalid ? "×" : isWarning ? "!" : "⌁";
  elements.lockTitle.textContent = isInvalid
    ? "补偿作废"
    : isWarning
      ? "漂移预警"
      : "已锁定";
  elements.lockCode.textContent = isInvalid
    ? "VOID · FAIL-CLOSED"
    : isWarning
      ? "GUARD · WARN"
      : "LOCKED · 01";
  elements.lockSub.textContent = isInvalid
    ? "旧补偿已旁路 · 必须重新测量"
    : isWarning
      ? "接近失效门限 · 保持监测"
      : "基线稳定 · 自动漂移监测中";

  const meterWidth = isInvalid
    ? 18
    : isWarning
      ? 58
      : 86 - clamp(Math.abs(state.drift.deltaMs), 0, 40);
  elements.lockMeter.style.width = `${meterWidth}%`;
  elements.lockMeter.style.background = isInvalid
    ? "var(--red)"
    : isWarning
      ? "var(--amber)"
      : "linear-gradient(90deg, var(--cyan), var(--lime))";
}

function renderEvents() {
  elements.eventCount.textContent = String(state.events.length).padStart(2, "0");
  elements.eventList.innerHTML = state.events
    .slice(0, 4)
    .map(
      (event) => `
        <div class="event-item ${event.tone}">
          <span class="event-time">${event.time}</span>
          <i class="event-dot"></i>
          <p class="event-copy">${event.text}</p>
        </div>
      `,
    )
    .join("");
}

function renderCompensation() {
  const host = currentHost();
  const comp = state.compensation ?? {
    pathMs: state.baselineMs,
    hostLeadMs: host.leadMs,
    manualTrimMs: 0,
    compensationMs: state.baselineMs + host.leadMs,
  };
  const signedAt = state.issuedAt ?? timeString();

  elements.compAvatar.textContent = host.initials;
  elements.compHostName.textContent = host.name;
  elements.compHostRole.textContent = `${host.role} · HOST-${pad(
    HOST_PROFILES.indexOf(host) + 1,
  )}`;
  elements.compValue.textContent = comp.compensationMs.toFixed(0);
  elements.compCode.textContent = `SYNC-${Math.round(comp.compensationMs)}-${host.initials}`;
  elements.compStamp.textContent = `${signedAt} 签发`;
  elements.formulaPath.textContent = comp.pathMs.toFixed(1);
  elements.formulaLead.textContent = signed(comp.hostLeadMs);
  elements.formulaTrim.textContent = signed(comp.manualTrimMs);
  elements.formulaTotal.textContent = state.invalid
    ? "VOID · 0.0 ms"
    : `${comp.compensationMs.toFixed(1)} ms`;
  elements.formulaPrecision.textContent = `± ${state.spreadMs.toFixed(1)} ms`;
  elements.compSeal.textContent = state.invalid ? "REVOKED" : state.applied ? "SIGNED" : "STANDBY";
  elements.hostState.innerHTML = state.invalid
    ? "<i></i> 待重测"
    : "<i></i> 在线";

  const alignmentGap = state.invalid ? 100 : state.applied ? 0 : Math.min(100, comp.pathMs / 10);
  elements.alignmentLabel.textContent = state.invalid
    ? "LOST"
    : state.applied
      ? "ALIGNED"
      : `${signed(comp.pathMs)} ms`;
  elements.alignmentLabel.style.color = state.invalid
    ? "var(--red)"
    : state.applied
      ? "var(--lime)"
      : "var(--amber)";
  elements.alignmentFill.style.width = state.invalid
    ? "100%"
    : state.applied
      ? "100%"
      : "42%";
  elements.returnTick.style.right = `${clamp(alignmentGap, 0, 100)}%`;
  elements.returnFoot.textContent = state.invalid
    ? "补偿已旁路"
    : state.applied
      ? "延迟返送 · 已对齐"
      : "原始返送";

  elements.applySwitch.disabled = state.invalid;
  elements.applySwitch.classList.toggle("is-on", state.applied && !state.invalid);
  elements.applySwitch.setAttribute(
    "aria-checked",
    String(state.applied && !state.invalid),
  );
  elements.applyState.textContent = state.invalid
    ? "BYPASS · 0 ms"
    : state.applied
      ? "READY · 已预置"
      : "HOLD · 未应用";
  elements.applyState.style.color = state.invalid
    ? "var(--red)"
    : state.applied
      ? "var(--lime)"
      : "var(--amber)";
}

function renderDriftChart() {
  const samples = state.driftSamples;
  const width = 620;
  const height = 150;
  const left = 18;
  const right = 48;
  const top = 8;
  const bottom = 8;
  const yMax = 150;
  const chartWidth = width - left - right;
  const chartHeight = height - top - bottom;
  const color = state.invalid
    ? "#ff625c"
    : state.drift.state === "warning"
      ? "#ffb45f"
      : "#78e8df";

  const xFor = (index) =>
    left + (samples.length <= 1 ? chartWidth : (index / (samples.length - 1)) * chartWidth);
  const yFor = (value) =>
    top + ((yMax - clamp(value, -yMax, yMax)) / (yMax * 2)) * chartHeight;

  const points = samples.map((sample, index) => ({
    x: xFor(index),
    y: yFor(sample.ms - state.baselineMs),
    value: sample.ms - state.baselineMs,
  }));
  const linePath = points
    .map((point, index) => `${index === 0 ? "M" : "L"}${point.x.toFixed(1)},${point.y.toFixed(1)}`)
    .join(" ");
  const areaPath = points.length
    ? `${linePath} L${points.at(-1).x.toFixed(1)},${height - bottom} L${points[0].x.toFixed(
        1,
      )},${height - bottom} Z`
    : "";
  const last = points.at(-1);

  const thresholdLine = (value, dash, stroke, label) => {
    const y = yFor(value);
    return `
      <line x1="${left}" y1="${y}" x2="${width - right}" y2="${y}"
        stroke="${stroke}" stroke-width="0.7" stroke-dasharray="${dash}" opacity="0.55" />
      <text x="${width - right + 5}" y="${y + 2}" fill="${stroke}"
        font-family="monospace" font-size="5.5" opacity="0.7">${label}</text>
    `;
  };

  elements.driftChart.innerHTML = `
    <defs>
      <linearGradient id="driftFill" x1="0" y1="0" x2="0" y2="1">
        <stop offset="0%" stop-color="${color}" stop-opacity="0.22" />
        <stop offset="100%" stop-color="${color}" stop-opacity="0" />
      </linearGradient>
      <filter id="lineGlow" x="-20%" y="-60%" width="140%" height="220%">
        <feGaussianBlur stdDeviation="2.2" result="blur" />
        <feMerge><feMergeNode in="blur" /><feMergeNode in="SourceGraphic" /></feMerge>
      </filter>
    </defs>
    ${thresholdLine(80, "4 4", "#ff625c", "+80")}
    ${thresholdLine(40, "2 4", "#ffb45f", "+40")}
    ${thresholdLine(0, "1 3", "#5e747e", "0")}
    ${thresholdLine(-40, "2 4", "#ffb45f", "−40")}
    ${thresholdLine(-80, "4 4", "#ff625c", "−80")}
    ${areaPath ? `<path d="${areaPath}" fill="url(#driftFill)" />` : ""}
    ${
      linePath
        ? `<path d="${linePath}" fill="none" stroke="${color}" stroke-width="1.4"
            vector-effect="non-scaling-stroke" filter="url(#lineGlow)" />`
        : ""
    }
    ${
      last
        ? `<circle cx="${last.x}" cy="${last.y}" r="3.2" fill="#071015"
            stroke="${color}" stroke-width="1.2" />
           <circle cx="${last.x}" cy="${last.y}" r="1.2" fill="${color}" />`
        : ""
    }
  `;

  if (last) {
    elements.chartNow.style.top = `${clamp((last.y / height) * 100 - 4, 2, 80)}%`;
    elements.chartNow.querySelector("strong").textContent =
      signed(last.value);
    elements.chartNow.querySelector("strong").style.color = color;
  }
}

function renderGuard() {
  const reason = driftReason(state.drift);
  const absoluteDrift = Math.abs(state.drift.deltaMs);
  let needle = 1;
  if (absoluteDrift <= DRIFT_POLICY.warnAbsMs) {
    needle = 1 + (absoluteDrift / DRIFT_POLICY.warnAbsMs) * 49;
  } else if (absoluteDrift <= DRIFT_POLICY.invalidAbsMs) {
    needle =
      50 +
      ((absoluteDrift - DRIFT_POLICY.warnAbsMs) /
        (DRIFT_POLICY.invalidAbsMs - DRIFT_POLICY.warnAbsMs)) *
        25;
  } else {
    needle = 75 + Math.min(24, ((absoluteDrift - DRIFT_POLICY.invalidAbsMs) / 80) * 24);
  }
  elements.guardNeedle.style.left = `${clamp(needle, 1, 99)}%`;
  elements.guardNeedle.style.background = state.invalid
    ? "var(--red)"
    : state.drift.state === "warning"
      ? "var(--amber)"
      : "var(--text)";
  elements.guardNeedle.style.boxShadow = `0 0 7px ${
    state.invalid ? "rgba(255,98,92,.8)" : "rgba(255,255,255,.7)"
  }`;

  const tone = state.invalid
    ? "bad"
    : state.drift.state === "warning"
      ? "warn"
      : "good";
  elements.guardState.className = `signal-state ${tone}`;
  elements.guardState.innerHTML = `<i></i> ${
    state.invalid ? "补偿失效" : state.drift.state === "warning" ? "漂移预警" : "守卫正常"
  }`;
  elements.guardBadge.textContent = state.invalid
    ? "VOID"
    : state.drift.state === "warning"
      ? "WARN"
      : "ARMED";
  elements.guardBadge.style.color = state.invalid
    ? "var(--red)"
    : state.drift.state === "warning"
      ? "var(--amber)"
      : "var(--lime)";
  elements.guardText.textContent = state.invalid
    ? `${reason}。旧补偿已旁路，必须重新测量后才能恢复。`
    : reason;
  elements.guardNote.textContent = `基线 ${state.baselineMs.toFixed(1)} ms · 最近采样 ${signed(
    state.drift.deltaMs,
  )} ms`;
  elements.injectDrift.disabled = state.invalid;
  elements.injectDrift.textContent = state.invalid
    ? "已失效 · 请重新测量"
    : "注入 +124 ms 漂移";

  elements.invalidBanner.hidden = !state.invalid;
  if (state.invalid) {
    elements.invalidReason.textContent = `${reason}。补偿输出已强制旁路为 0 ms。`;
  }
  elements.dashboard.classList.toggle("is-invalid", state.invalid);
  elements.compensationPanel.classList.toggle("is-invalid", state.invalid);
}

function renderAll() {
  renderHosts();
  renderStages();
  renderMetrics();
  renderCalibrationSummary();
  renderLock();
  renderCompensation();
  renderGuard();
  renderDriftChart();
  renderEvents();
}

function wait(ms) {
  return new Promise((resolve) => window.setTimeout(resolve, ms));
}

function showSamplingOverlay() {
  const overlay = document.createElement("div");
  overlay.className = "sampling is-visible";
  overlay.innerHTML = `
    <div class="sampling-card" role="status" aria-live="polite">
      <strong>正在测量返送链路</strong>
      <p>沿采集到监看逐段注入时间戳探针，并执行中位数归并。</p>
      <div class="sampling-bar"><i></i></div>
      <div class="sampling-meta">
        <span data-sampling-stage>CAP · 采集中</span>
        <span data-sampling-count>0 / 7</span>
      </div>
    </div>
  `;
  document.body.appendChild(overlay);
  return {
    overlay,
    bar: overlay.querySelector(".sampling-bar i"),
    stage: overlay.querySelector("[data-sampling-stage]"),
    count: overlay.querySelector("[data-sampling-count]"),
  };
}

function completeMeasurement(samples, { initial = false } = {}) {
  state.stageSamples = samples;
  state.stages = summarizeStages(samples);
  state.baselineMs = totalDelay(state.stages);
  state.spreadMs = totalSpread(state.stages);
  state.compensation = deriveCompensation({
    stages: state.stages,
    hostLeadMs: currentHost().leadMs,
  });
  state.issuedAt = timeString();
  state.driftSamples = createSeededSamples({
    baselineMs: state.baselineMs,
    endAt: Date.now(),
  });
  state.drift = driftFromSamples({
    baselineMs: state.baselineMs,
    samples: state.driftSamples,
  });
  state.invalid = false;
  state.applied = true;
  state.driftBias = 0;

  if (!initial) {
    addEvent(
      `链路重测完成 · 基线 <strong>${state.baselineMs.toFixed(1)} ms</strong>`,
      "good",
    );
    addEvent(
      `补偿重签 · <strong>${currentHost().name} ${state.compensation.compensationMs.toFixed(
        0,
      )} ms</strong>`,
      "good",
    );
  }

  renderAll();
}

async function runMeasurement() {
  if (state.measuring) return;
  state.measuring = true;
  elements.measureButton.disabled = true;
  elements.measureLabel.textContent = "正在采样…";
  elements.measureHint.textContent = "逐段注入时间戳探针";
  elements.issueButton.disabled = true;
  const overlay = showSamplingOverlay();

  for (let index = 0; index < STAGES.length; index += 1) {
    const stage = STAGES[index];
    const card = elements.stageTrack.querySelector(`[data-stage="${stage.id}"]`);
    card?.classList.add("is-measuring");
    overlay.stage.textContent = `${stage.code} · ${stage.name}`;
    overlay.count.textContent = `${index + 1} / ${STAGES.length}`;
    overlay.bar.style.width = `${((index + 1) / STAGES.length) * 100}%`;
    await wait(MEASURE_DELAY);
    card?.classList.remove("is-measuring");
  }

  const samples = buildMeasuredSamples();
  completeMeasurement(samples);
  overlay.overlay.classList.remove("is-visible");
  window.setTimeout(() => overlay.overlay.remove(), 220);
  state.measuring = false;
  elements.measureButton.disabled = false;
  elements.measureLabel.textContent = "重新测量链路";
  elements.measureHint.textContent = "7 段 · 8 次探测 · 约 2 秒";
  elements.issueButton.disabled = false;
  showToast(
    `${currentHost().name} 的返送补偿已重签为 ${compensationValue().toFixed(0)} ms。`,
  );
}

let toastTimer = 0;

function showToast(message, tone = "normal") {
  window.clearTimeout(toastTimer);
  elements.toast.textContent = message;
  elements.toast.classList.toggle("is-error", tone === "error");
  elements.toast.classList.add("is-visible");
  toastTimer = window.setTimeout(() => {
    elements.toast.classList.remove("is-visible");
  }, 4200);
}

function invalidateCompensation() {
  if (state.invalid) return;
  state.invalid = true;
  state.applied = false;
  addEvent(
    `漂移越限 <strong>${signed(state.drift.deltaMs)} ms</strong> · 补偿已作废`,
    "bad",
  );
  addEvent("FAIL-CLOSED · 返送延时器旁路至 0 ms", "bad");
  renderAll();
  showToast("补偿已强制失效并旁路。必须重新测量后才能恢复。", "error");
}

function injectDrift() {
  if (state.invalid || state.measuring) return;
  const now = Date.now();
  state.driftBias = 124;
  state.driftSamples.push(
    { at: now - 1100, ms: state.baselineMs + 117.8 },
    { at: now - 550, ms: state.baselineMs + 123.1 },
    { at: now, ms: state.baselineMs + 124.6 },
  );
  state.driftSamples = state.driftSamples.slice(-18);
  const previousState = state.drift.state;
  state.drift = driftFromSamples({
    baselineMs: state.baselineMs,
    samples: state.driftSamples,
  });
  if (previousState !== "warning") {
    addEvent("漂移进入预警区 · 继续观察变化率", "warn");
  }
  if (state.drift.state === "invalid") {
    invalidateCompensation();
  } else {
    renderAll();
  }
}

function sampleBackgroundDrift() {
  if (state.measuring || state.invalid) return;
  const now = Date.now();
  const previous = state.drift.deltaMs;
  const noise = (Math.random() - 0.5) * 2.2;
  const target = state.driftBias;
  const delta =
    target === 0
      ? clamp(previous * 0.55 + noise, -4.5, 4.5)
      : clamp(target + noise, target - 3, target + 3);

  state.driftSamples.push({
    at: now,
    ms: Number((state.baselineMs + delta).toFixed(1)),
  });
  state.driftSamples = state.driftSamples.slice(-18);
  const previousState = state.drift.state;
  state.drift = driftFromSamples({
    baselineMs: state.baselineMs,
    samples: state.driftSamples,
  });

  if (state.drift.state === "invalid") {
    invalidateCompensation();
    return;
  }
  if (state.drift.state === "warning" && previousState !== "warning") {
    addEvent("链路漂移进入预警区 · 补偿仍有效", "warn");
  }
  renderMetrics();
  renderLock();
  renderGuard();
  renderDriftChart();
  renderEvents();
}

function renderRawSamples() {
  const rows = state.stages
    .map((stage) => {
      const values = state.stageSamples[stage.id] ?? [];
      return `
        <tr>
          <td><span style="color:${STAGE_COLORS[STAGES.indexOf(stage)]}">${stage.code}</span></td>
          <td>${stage.name}</td>
          <td>${stage.measuredMs.toFixed(1)}</td>
          <td>${values.map((value) => value.toFixed(1)).join(" · ")}</td>
        </tr>
      `;
    })
    .join("");

  return `
    <div class="sampling is-visible" data-raw-overlay>
      <div class="sampling-card raw-card" role="dialog" aria-modal="true" aria-label="原始采样">
        <div class="raw-head">
          <div>
            <strong>原始采样</strong>
            <p>每段 8 次探针 · 中位数归并 · 单位 ms</p>
          </div>
          <button class="ghost-button" type="button" data-close-raw>关闭</button>
        </div>
        <div class="raw-table-wrap">
          <table class="raw-table">
            <thead><tr><th>段</th><th>节点</th><th>中位数</th><th>采样序列</th></tr></thead>
            <tbody>${rows}</tbody>
          </table>
        </div>
        <div class="raw-foot">
          <span>基线 ${state.baselineMs.toFixed(1)} ms</span>
          <span>合成不确定度 ± ${state.spreadMs.toFixed(1)} ms</span>
          <span>${state.invalid ? "补偿状态：VOID" : "补偿状态：SIGNED"}</span>
        </div>
      </div>
    </div>
  `;
}

function showRawSamples() {
  const wrapper = document.createElement("div");
  wrapper.innerHTML = renderRawSamples();
  const overlay = wrapper.firstElementChild;
  document.body.appendChild(overlay);

  const close = () => overlay.remove();
  overlay.addEventListener("click", (event) => {
    if (event.target === overlay || event.target.closest("[data-close-raw]")) close();
  });
  const onKey = (event) => {
    if (event.key === "Escape") {
      close();
      document.removeEventListener("keydown", onKey);
    }
  };
  document.addEventListener("keydown", onKey);
  overlay.querySelector("[data-close-raw]")?.focus();
}

async function playAlignmentPulse() {
  if (state.invalid) {
    showToast("补偿已失效，试听脉冲已取消。请先重新测量。", "error");
    return;
  }
  const AudioContextClass =
    window.AudioContext ?? window.webkitAudioContext;
  if (!AudioContextClass) {
    showToast("当前浏览器不支持 Web Audio，无法试听。", "error");
    return;
  }

  const context = new AudioContextClass();
  await context.resume();
  const start = context.currentTime + 0.08;
  const cueOffset = state.applied ? 0 : compensationValue() / 1000;

  const pulse = (frequency, offset, duration = 0.045, volume = 0.17) => {
    const oscillator = context.createOscillator();
    const gain = context.createGain();
    const at = start + offset;
    oscillator.type = "sine";
    oscillator.frequency.setValueAtTime(frequency, at);
    gain.gain.setValueAtTime(0.0001, at);
    gain.gain.exponentialRampToValueAtTime(volume, at + 0.004);
    gain.gain.exponentialRampToValueAtTime(0.0001, at + duration);
    oscillator.connect(gain).connect(context.destination);
    oscillator.start(at);
    oscillator.stop(at + duration + 0.01);
  };

  pulse(880, 0);
  pulse(523.25, cueOffset);
  window.setTimeout(() => context.close(), (cueOffset + 0.4) * 1000);
  showToast(
    state.applied
      ? "双脉冲已重合：本地口令与返送落在同一时刻。"
      : `试听将间隔 ${compensationValue().toFixed(0)} ms；当前补偿处于 HOLD。`,
  );
}

function selectHost(hostId) {
  if (hostId === state.hostId) return;
  const host = HOST_PROFILES.find((item) => item.id === hostId);
  if (!host) return;
  state.hostId = host.id;
  state.compensation = deriveCompensation({
    stages: state.stages,
    hostLeadMs: host.leadMs,
  });
  state.issuedAt = timeString();
  addEvent(
    `返送对象切换 · <strong>${host.name}</strong> · 个人提前量 ${signed(
      host.leadMs,
      0,
    )} ms`,
    "good",
  );
  renderAll();
  if (state.invalid) {
    showToast(`${host.name} 当前无有效补偿，需重新测量后签发。`, "error");
  } else {
    showToast(
      `已为 ${host.name} 切换补偿：${state.compensation.compensationMs.toFixed(
        0,
      )} ms。`,
    );
  }
}

function bindEvents() {
  elements.measureButton.addEventListener("click", runMeasurement);
  elements.issueButton.addEventListener("click", runMeasurement);
  elements.bannerRemediate.addEventListener("click", runMeasurement);
  elements.injectDrift.addEventListener("click", injectDrift);
  elements.showRaw.addEventListener("click", showRawSamples);
  elements.listenButton.addEventListener("click", () => {
    playAlignmentPulse().catch(() => {
      showToast("音频试听启动失败，请检查浏览器音频权限。", "error");
    });
  });

  elements.hostList.addEventListener("click", (event) => {
    const button = event.target.closest("[data-host]");
    if (button) selectHost(button.dataset.host);
  });

  elements.applySwitch.addEventListener("click", () => {
    if (state.invalid) return;
    state.applied = !state.applied;
    addEvent(
      state.applied
        ? "<strong>补偿已应用</strong> · 返送延时器接管口令"
        : "<strong>补偿保持</strong> · 返送延时器旁路",
      state.applied ? "good" : "warn",
    );
    renderAll();
    showToast(
      state.applied
        ? `已应用 ${compensationValue().toFixed(0)} ms 个性化返送补偿。`
        : "补偿已保持但旁路，当前使用原始返送。",
    );
  });
}

function bootstrap() {
  const now = Date.now();
  completeMeasurement(buildInitialSamples(), { initial: true });
  state.events = [
    {
      id: 4,
      time: timeString(new Date(now - 1000)),
      text: "漂移守卫已布防 · 门限 <strong>±80 ms / ±18 ms/s</strong>",
      tone: "good",
    },
    {
      id: 3,
      time: timeString(new Date(now - 3000)),
      text: `补偿签发 · <strong>林澈 ${state.compensation.compensationMs.toFixed(
        0,
      )} ms</strong> · FAIL-CLOSED`,
      tone: "good",
    },
    {
      id: 2,
      time: timeString(new Date(now - 5000)),
      text: `7 段链路测量完成 · 基线 <strong>${state.baselineMs.toFixed(
        1,
      )} ms</strong>`,
      tone: "good",
    },
    {
      id: 1,
      time: timeString(new Date(now - 8000)),
      text: "探针会话 <strong>04-0040</strong> 已建立 · 48 kHz",
      tone: "good",
    },
  ];
  state.eventId = 4;
  renderEvents();
  bindEvents();
  updateMasterClock();
  window.setInterval(updateMasterClock, 80);
  window.setInterval(sampleBackgroundDrift, 3200);
}

bootstrap();
