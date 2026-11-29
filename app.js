import {
  INITIAL_STATE,
  detectBackupLoops,
  resolveAllDestinations,
  resolveDestination
} from "./src/model.js";

const TONES = {
  mint: "var(--mint)",
  blue: "var(--blue)",
  violet: "var(--violet)",
  amber: "var(--amber)",
  rose: "var(--rose)",
  cyan: "var(--cyan)",
  slate: "var(--slate)",
  green: "var(--green)"
};

const state = structuredClone(INITIAL_STATE);
const sourceById = new Map(state.sources.map((source) => [source.id, source]));
const portById = new Map(state.ports.map((port) => [port.id, port]));
const destinationById = new Map(
  state.destinations.map((destination) => [destination.id, destination])
);

let activeDestination = "PGM";
let stagedSourceId = state.crosspoints.PGM.sourceId;
let stagedBarsHold = state.crosspoints.PGM.barsHold;
let preview = null;

const els = {
  clock: document.querySelector("#clock"),
  healthChips: document.querySelector("#healthChips"),
  onAirCard: document.querySelector("#onAirCard"),
  onAirState: document.querySelector("#onAirState"),
  onAirGlyph: document.querySelector("#onAirGlyph"),
  onAirName: document.querySelector("#onAirName"),
  onAirCode: document.querySelector("#onAirCode"),
  onAirNote: document.querySelector("#onAirNote"),
  onAirFacts: document.querySelector("#onAirFacts"),
  signalWindow: document.querySelector("#signalWindow"),
  windowDest: document.querySelector("#windowDest"),
  windowStatus: document.querySelector("#windowStatus"),
  windowSource: document.querySelector("#windowSource"),
  onAirFooter: document.querySelector("#onAirFooter"),
  mappingBody: document.querySelector("#mappingBody"),
  matrixScroll: document.querySelector("#matrixScroll"),
  destinationTabs: document.querySelector("#destinationTabs"),
  sourceSelect: document.querySelector("#sourceSelect"),
  barsHoldToggle: document.querySelector("#barsHoldToggle"),
  validationBadge: document.querySelector("#validationBadge"),
  finalSourceCard: document.querySelector("#finalSourceCard"),
  finalGlyph: document.querySelector("#finalGlyph"),
  finalName: document.querySelector("#finalName"),
  finalPort: document.querySelector("#finalPort"),
  finalCode: document.querySelector("#finalCode"),
  resolveChain: document.querySelector("#resolveChain"),
  intentRow: document.querySelector("#intentRow"),
  issueList: document.querySelector("#issueList"),
  applyButton: document.querySelector("#applyButton"),
  applyNote: document.querySelector("#applyNote"),
  detectionBody: document.querySelector("#detectionBody"),
  rescanButton: document.querySelector("#rescanButton"),
  toastRegion: document.querySelector("#toastRegion")
};

function escapeHtml(value) {
  return String(value ?? "").replace(/[&<>"']/g, (character) => {
    const entities = {
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;"
    };
    return entities[character];
  });
}

function sourceStyle(source) {
  return `--src-color:${TONES[source?.tone] ?? "var(--muted)"}`;
}

function sourceGlyph(source) {
  return escapeHtml(source?.shortLabel?.replace(/\s/g, "").slice(0, 1) ?? "×");
}

function portLabel(port) {
  return port ? `${port.id} · ${port.connector}` : "无物理端口";
}

function getCurrentState() {
  return {
    resolutions: resolveAllDestinations(state),
    loops: detectBackupLoops(state.backups)
  };
}

function isDirty() {
  const crosspoint = state.crosspoints[activeDestination];
  return (
    stagedSourceId !== crosspoint.sourceId ||
    stagedBarsHold !== crosspoint.barsHold
  );
}

function updateClock() {
  els.clock.textContent = new Intl.DateTimeFormat("zh-CN", {
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
    timeZone: "Asia/Shanghai"
  }).format(new Date());
}

function renderHealth(resolutions, loops) {
  const sourceless = Object.values(resolutions).filter(
    (result) => !result.finalSource
  );
  const liveOutputs = state.destinations.length - sourceless.length;
  const chips = [
    `<span class="health-chip">${liveOutputs} / ${state.destinations.length} 路有源</span>`
  ];

  if (loops.length) {
    chips.push(
      `<span class="health-chip warning">${loops.length} 条备份环</span>`
    );
  }

  if (sourceless.length) {
    chips.push(
      `<span class="health-chip danger">${sourceless.length} 路无源</span>`
    );
  }

  if (!loops.length && !sourceless.length) {
    chips.push(`<span class="health-chip">拓扑正常</span>`);
  }

  els.healthChips.innerHTML = chips.join("");
}

function renderOnAir(resolutions) {
  const resolution = resolutions.PGM;
  const finalSource = resolution.finalSource;
  const finalPort = resolution.finalPort;
  const selectedSource = sourceById.get(resolution.sourceId);
  const selectedPort = portById.get(selectedSource?.portId);
  const modeClass = finalSource ? `mode-${resolution.mode}` : "mode-empty";

  els.onAirCard.style.setProperty(
    "--src-color",
    finalSource ? TONES[finalSource.tone] : "var(--red)"
  );
  els.onAirGlyph.textContent = sourceGlyph(finalSource);
  els.onAirName.textContent = finalSource?.label ?? "无可用信号";
  els.onAirCode.textContent = finalSource
    ? `${finalSource.shortLabel} · ${finalSource.id}`
    : "NO SIGNAL · OUTPUT BLOCKED";
  els.onAirNote.innerHTML = describeOnAir(resolution, selectedSource, selectedPort);

  const stateLabel = {
    "bars-hold": ["彩条保持", "warning"],
    bars: ["彩条输出", "warning"],
    backup: ["备份接管", "live"],
    primary: ["信号锁定", "live"],
    "no-source": ["无源", "danger"],
    loop: ["链路成环", "danger"]
  }[resolution.mode] ?? ["待确认", "warning"];
  els.onAirState.innerHTML = `<span class="state-pill ${stateLabel[1]}">${stateLabel[0]}</span>`;

  els.onAirFacts.innerHTML = [
    `<span class="fact-chip">端口 <b>${escapeHtml(finalPort?.id ?? "—")}</b></span>`,
    `<span class="fact-chip">逻辑 <b>${escapeHtml(finalSource?.shortLabel ?? "—")}</b></span>`,
    `<span class="fact-chip">备份 <b>${escapeHtml(
      state.backups[resolution.sourceId]
        ? sourceById.get(state.backups[resolution.sourceId])?.shortLabel ?? "—"
        : "无"
    )}</b></span>`,
    `<span class="fact-chip">交叉点 <b>${escapeHtml(selectedSource?.shortLabel ?? "空")}</b></span>`
  ].join("");

  els.signalWindow.className = `signal-window ${modeClass}`;
  els.signalWindow.style.setProperty(
    "--src-color",
    finalSource ? TONES[finalSource.tone] : "var(--red)"
  );
  els.windowDest.textContent = "PGM";
  els.windowStatus.textContent = finalSource ? "ON AIR" : "NO SOURCE";
  els.windowSource.textContent = finalSource?.shortLabel ?? "NO SIG";

  const backupId = state.backups[resolution.sourceId];
  const backupSource = backupId ? sourceById.get(backupId) : null;
  const details = [
    ["物理端口", portLabel(finalPort), finalPort?.online ? "" : "bad"],
    ["逻辑源", finalSource ? `${finalSource.shortLabel} / ${finalSource.id}` : "未解析", finalSource ? "" : "bad"],
    ["备份源", backupSource?.shortLabel ?? "未配置", backupSource ? "" : ""],
    [
      "当前交叉点",
      selectedSource ? `${selectedSource.shortLabel} / ${selectedPort?.id ?? "—"}` : "空",
      resolution.barsHold ? "warn" : ""
    ]
  ];

  els.onAirFooter.innerHTML = details
    .map(
      ([label, value, toneClass]) => `
        <div class="on-air-detail">
          <span>${label}</span>
          <strong class="${toneClass}">${escapeHtml(value)}</strong>
        </div>
      `
    )
    .join("");
}

function describeOnAir(resolution, selectedSource, selectedPort) {
  if (resolution.mode === "bars-hold") {
    return `<strong>彩条保持生效。</strong> 交叉点仍预选 ${escapeHtml(
      selectedSource?.shortLabel ?? "空源"
    )} / ${escapeHtml(selectedPort?.id ?? "—")}，实际上屏为 P04 标准彩条，不再误标为主机位。`;
  }

  if (resolution.mode === "backup") {
    return `<strong>主路失锁，备份接管。</strong> ${escapeHtml(
      selectedSource?.shortLabel ?? "预选源"
    )} 无有效信号，最终画面来自 ${escapeHtml(
      resolution.finalSource?.label ?? "备份源"
    )} / ${escapeHtml(resolution.finalPort?.id ?? "—")}。`;
  }

  if (!resolution.finalSource) {
    const lastStep = resolution.selected.chain.at(-1);
    return `<strong>输出无源。</strong> 交叉点预选 ${escapeHtml(
      selectedSource?.shortLabel ?? "空源"
    )}，其主端口 ${escapeHtml(
      lastStep?.port?.id ?? "—"
    )} 离线且没有可用备份。`;
  }

  return `信号链完整，画面由 ${escapeHtml(
    resolution.finalSource.shortLabel
  )} / ${escapeHtml(resolution.finalPort?.id ?? "—")} 提供。`;
}

function renderMapping(resolutions, loops) {
  const loopIds = new Set(loops.flat());
  els.mappingBody.innerHTML = state.sources
    .map((source) => {
      const port = portById.get(source.portId);
      const directDestinations = state.destinations.filter(
        (destination) =>
          state.crosspoints[destination.id].sourceId === source.id
      );
      const backupDestinations = state.destinations.filter((destination) => {
        const result = resolutions[destination.id];
        return (
          result.sourceId !== source.id &&
          result.finalSource?.id === source.id
        );
      });
      const finalDestinations = state.destinations.filter(
        (destination) => resolutions[destination.id].finalSource?.id === source.id
      );
      const backupId = state.backups[source.id];
      const backupSource = backupId ? sourceById.get(backupId) : null;
      const isLoop = backupId && loopIds.has(source.id);
      const crosspointChips = [
        ...directDestinations.map(
          (destination) =>
            `<span class="crosspoint-chip" title="当前交叉点指向 ${escapeHtml(source.shortLabel)}">${escapeHtml(destination.id)}</span>`
        ),
        ...backupDestinations.map(
          (destination) =>
            `<span class="crosspoint-chip backup" title="作为备份源承载 ${escapeHtml(destination.id)}">${escapeHtml(destination.id)} 备</span>`
        )
      ];

      let mappingState = ["信号正常", ""];
      if (finalDestinations.length) {
        mappingState = ["上屏中", "live"];
      } else if (backupDestinations.length) {
        mappingState = ["备份承载", "backup"];
      } else if (!port?.online) {
        mappingState = ["无信号", "offline"];
      } else if (isLoop) {
        mappingState = ["备份环", "warning"];
      }

      return `
        <tr>
          <td>
            <div class="port-cell">
              <span class="port-index">${escapeHtml(port?.id ?? "—")}</span>
              <span>
                <strong>${escapeHtml(port?.connector ?? "未绑定")}</strong>
                <small>${escapeHtml(port?.name ?? "未分配")}</small>
              </span>
            </div>
          </td>
          <td>
            <div class="source-cell" style="${sourceStyle(source)}">
              <i class="source-tone"></i>
              <span>
                <strong>${escapeHtml(source.label)}</strong>
                <small>${escapeHtml(source.shortLabel)} · ${escapeHtml(source.id)}</small>
              </span>
            </div>
          </td>
          <td>
            <div class="backup-cell">
              ${
                backupSource
                  ? `<span class="backup-target ${isLoop ? "loop" : ""}">
                      <span class="backup-arrow">${isLoop ? "⇄" : "→"}</span>
                      ${escapeHtml(backupSource.shortLabel)}
                      ${isLoop ? "· 环" : ""}
                    </span>`
                  : `<span class="backup-target none">未配置</span>`
              }
            </div>
          </td>
          <td>
            <div class="crosspoint-chips">
              ${crosspointChips.join("") || '<span class="backup-target none">—</span>'}
            </div>
          </td>
          <td>
            <span class="mapping-state ${mappingState[1]}">${mappingState[0]}</span>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderMatrix(resolutions) {
  const headers = state.sources
    .map(
      (source) => `
        <th scope="col" title="${escapeHtml(source.label)}">
          ${escapeHtml(source.shortLabel)}
          <span>${escapeHtml(source.portId)}</span>
        </th>
      `
    )
    .join("");

  const rows = state.destinations
    .map((destination) => {
      const crosspoint = state.crosspoints[destination.id];
      const result = resolutions[destination.id];
      const cells = state.sources
        .map((source) => {
          const isCurrent = crosspoint.sourceId === source.id;
          const isStaged =
            activeDestination === destination.id && stagedSourceId === source.id;
          const isBackup =
            state.backups[crosspoint.sourceId] === source.id ||
            (activeDestination === destination.id &&
              state.backups[stagedSourceId] === source.id);
          const classes = [
            "matrix-cell",
            isCurrent ? "is-current" : "",
            isStaged ? "is-staged" : "",
            isBackup ? "is-backup" : ""
          ]
            .filter(Boolean)
            .join(" ");
          const label = `${destination.id} 预检 ${source.label}，物理端口 ${source.portId}`;

          return `
            <td>
              <button
                class="${classes}"
                type="button"
                data-destination="${escapeHtml(destination.id)}"
                data-source="${escapeHtml(source.id)}"
                aria-label="${escapeHtml(label)}"
                title="${escapeHtml(label)}"
              ></button>
            </td>
          `;
        })
        .join("");

      const stateText = result.finalSource
        ? result.finalSource.shortLabel
        : "无源";
      return `
        <tr class="matrix-row ${activeDestination === destination.id ? "is-selected" : ""}">
          <th scope="row">
            <span class="dest-cell">
              <span>
                <strong>${escapeHtml(destination.id)}</strong>
                <small>${escapeHtml(stateText)}</small>
              </span>
            </span>
          </th>
          ${cells}
        </tr>
      `;
    })
    .join("");

  els.matrixScroll.innerHTML = `
    <table class="crosspoint-matrix">
      <thead>
        <tr>
          <th scope="col">输出 / 源</th>
          ${headers}
        </tr>
      </thead>
      <tbody>${rows}</tbody>
    </table>
  `;
}

function renderDestinationControls() {
  els.destinationTabs.innerHTML = state.destinations
    .map(
      (destination) => `
        <button
          class="destination-tab ${activeDestination === destination.id ? "is-active" : ""}"
          type="button"
          data-destination="${escapeHtml(destination.id)}"
          title="${escapeHtml(destination.label)} / ${escapeHtml(destination.hint)}"
        >${escapeHtml(destination.id)}</button>
      `
    )
    .join("");
}

function renderResolveChain() {
  const nodes = [];
  const steps = preview.selected.chain;

  if (!steps.length) {
    nodes.push('<span class="chain-node">空交叉点</span>');
  }

  steps.forEach((step, index) => {
    const isBackup = step.via === "backup";
    const isFinal = preview.finalSource?.id === step.source.id;
    nodes.push(`
      <span class="chain-node ${isBackup ? "is-backup" : ""} ${isFinal ? "is-final" : ""}">
        <b>${escapeHtml(step.source.shortLabel)}</b>
        ${escapeHtml(step.port?.id ?? "LOST")}
      </span>
    `);
    if (index < steps.length - 1) {
      nodes.push('<span class="chain-arrow">›</span>');
    }
  });

  if (preview.barsHold) {
    nodes.push('<span class="chain-arrow">›</span>');
    nodes.push(
      '<span class="chain-node is-final"><b>BARS</b> HOLD</span>'
    );
  } else if (!preview.finalSource) {
    nodes.push('<span class="chain-arrow">›</span>');
    nodes.push('<span class="chain-node is-error">NO SIGNAL</span>');
  }

  nodes.push('<span class="chain-arrow">→</span>');
  nodes.push(
    `<span class="chain-node is-final">OUT <b>${escapeHtml(activeDestination)}</b></span>`
  );

  els.resolveChain.innerHTML = nodes.join("");
}

function renderPreflight() {
  const source = sourceById.get(stagedSourceId);
  const finalSource = preview.finalSource;
  const finalPort = preview.finalPort;
  const dirty = isDirty();
  const hasWarning = preview.issues.some(
    (issue) => issue.severity === "warning"
  );

  renderDestinationControls();
  els.sourceSelect.value = stagedSourceId;
  els.barsHoldToggle.checked = stagedBarsHold;

  els.finalSourceCard.classList.toggle("is-empty", !finalSource);
  els.finalSourceCard.style.setProperty(
    "--src-color",
    finalSource ? TONES[finalSource.tone] : "var(--red)"
  );
  els.finalGlyph.textContent = sourceGlyph(finalSource);
  els.finalName.textContent = finalSource?.label ?? "无可用来源";
  els.finalPort.textContent = finalSource
    ? portLabel(finalPort)
    : "NO VIABLE SIGNAL";
  els.finalCode.textContent = finalSource?.shortLabel ?? "—";

  if (preview.isBlocked) {
    els.validationBadge.className = "validation-badge error";
    els.validationBadge.textContent = "禁止切换";
  } else if (!dirty) {
    els.validationBadge.className = "validation-badge";
    els.validationBadge.textContent = "当前路由";
  } else if (hasWarning) {
    els.validationBadge.className = "validation-badge warning";
    els.validationBadge.textContent = "预检通过 · 有提示";
  } else {
    els.validationBadge.className = "validation-badge";
    els.validationBadge.textContent = "预检通过";
  }

  renderResolveChain();

  if (preview.barsHold) {
    els.intentRow.innerHTML = `控制意图：交叉点预选 <strong>${escapeHtml(
      source?.shortLabel ?? "空源"
    )}</strong>，彩条保持只锁定画面，不改写该逻辑标签。`;
  } else if (preview.mode === "backup") {
    els.intentRow.innerHTML = `控制意图：交叉点指向 <strong>${escapeHtml(
      source?.shortLabel ?? "空源"
    )}</strong>；主路失锁，最终由备份 <strong>${escapeHtml(
      finalSource?.shortLabel ?? "—"
    )}</strong> 上屏。`;
  } else {
    els.intentRow.innerHTML = `控制意图：交叉点指向 <strong>${escapeHtml(
      source?.shortLabel ?? "空源"
    )}</strong>，最终来源以左侧校验结果为准。`;
  }

  els.issueList.innerHTML = preview.issues
    .map(
      (issue) => `
        <div class="issue ${issue.severity}">
          ${escapeHtml(issue.message)}
        </div>
      `
    )
    .join("");

  const actionText = els.applyButton.querySelector("span");
  els.applyButton.disabled = !dirty || preview.isBlocked;
  els.applyButton.classList.toggle("danger", preview.isBlocked);

  if (preview.isBlocked) {
    actionText.textContent = "切换已锁定";
    els.applyNote.textContent =
      "无源状态已阻断操作。请先恢复物理端口，或为该逻辑源配置可用备份。";
  } else if (!dirty) {
    actionText.textContent = "当前路由已生效";
    els.applyNote.textContent = `当前 ${activeDestination} 已指向该交叉点，最终来源为 ${
      finalSource ? `${finalSource.label} / ${finalPort.id}` : "无源"
    }。`;
  } else {
    actionText.textContent = `执行切换 · ${activeDestination}`;
    els.applyNote.textContent = `切换前确认：最终来源将是 ${
      finalSource ? `${finalSource.label} / ${finalPort.id}` : "无源"
    }${preview.barsHold ? "（彩条保持）" : ""}。`;
  }
}

function renderDetection(resolutions, loops) {
  const items = [];

  loops.forEach((loop) => {
    const labels = loop.map((id) => sourceById.get(id)?.shortLabel ?? id);
    items.push(`
      <div class="detect-item warning">
        <span class="detect-icon">∞</span>
        <div class="detect-copy">
          <strong>检测到备份环</strong>
          <p>备份指向首尾相接，主路失锁时不会进入安全状态。</p>
          <div class="loop-path">
            ${labels
              .map(
                (label, index) =>
                  `${index ? "<i>⇄</i>" : ""}<span>${escapeHtml(label)}</span>`
              )
              .join("")}
          </div>
        </div>
      </div>
    `);
  });

  Object.entries(resolutions)
    .filter(([, result]) => !result.finalSource)
    .forEach(([destinationId, result]) => {
      const selected = sourceById.get(result.sourceId);
      const destination = destinationById.get(destinationId);
      const lastPort = result.selected.chain.at(-1)?.port;
      items.push(`
        <div class="detect-item error">
          <span class="detect-icon">!</span>
          <div class="detect-copy">
            <strong>${escapeHtml(destination?.label ?? destinationId)} 无源</strong>
            <p>${escapeHtml(selected?.shortLabel ?? "空交叉点")} · ${
              lastPort ? `${escapeHtml(lastPort.id)} 离线` : "未绑定端口"
            }，无可用备份。</p>
          </div>
        </div>
      `);
    });

  Object.entries(resolutions)
    .filter(([, result]) => result.mode === "backup")
    .forEach(([destinationId, result]) => {
      items.push(`
        <div class="detect-item">
          <span class="detect-icon">↗</span>
          <div class="detect-copy">
            <strong>${escapeHtml(destinationId)} 正在使用备份</strong>
            <p>${escapeHtml(sourceById.get(result.sourceId)?.shortLabel ?? "主路")} 离线，已解析至 ${escapeHtml(
              result.finalSource.shortLabel
            )} / ${escapeHtml(result.finalPort.id)}。</p>
          </div>
        </div>
      `);
    });

  const offlinePorts = state.ports.filter((port) => !port.online);
  if (offlinePorts.length) {
    items.push(`
      <div class="detect-item">
        <span class="detect-icon">○</span>
        <div class="detect-copy">
          <strong>${offlinePorts.length} 个物理端口离线</strong>
          <p>${offlinePorts
            .map((port) => `${escapeHtml(port.id)} ${escapeHtml(port.name)}`)
            .join(" · ")}</p>
        </div>
      </div>
    `);
  }

  if (!items.length) {
    items.push(
      '<div class="detect-empty">未发现环路、无源交叉点或离线端口</div>'
    );
  }

  els.detectionBody.innerHTML = `<div class="detection-body">${items.join("")}</div>`;
}

function render() {
  const { resolutions, loops } = getCurrentState();
  preview = resolveDestination(state, activeDestination, {
    sourceId: stagedSourceId,
    barsHold: stagedBarsHold
  });

  renderHealth(resolutions, loops);
  renderOnAir(resolutions);
  renderMapping(resolutions, loops);
  renderMatrix(resolutions);
  renderPreflight();
  renderDetection(resolutions, loops);
}

function initSourceOptions() {
  els.sourceSelect.innerHTML = state.sources
    .map((source) => {
      const port = portById.get(source.portId);
      const status = port?.online ? "" : " · 无信号";
      return `<option value="${escapeHtml(source.id)}">${escapeHtml(
        source.shortLabel
      )} · ${escapeHtml(source.label)} · ${escapeHtml(port?.id ?? "—")}${status}</option>`;
    })
    .join("");
}

function selectDestination(destinationId) {
  activeDestination = destinationId;
  const crosspoint = state.crosspoints[destinationId];
  stagedSourceId = crosspoint.sourceId;
  stagedBarsHold = crosspoint.barsHold;
  render();
}

function stageSource(destinationId, sourceId) {
  activeDestination = destinationId;
  stagedSourceId = sourceId;
  stagedBarsHold = state.crosspoints[destinationId].barsHold;
  render();
}

function showToast(title, message) {
  const toast = document.createElement("div");
  toast.className = "toast";
  toast.innerHTML = `<strong>${escapeHtml(title)}</strong><span>${escapeHtml(
    message
  )}</span>`;
  els.toastRegion.appendChild(toast);

  window.setTimeout(() => {
    toast.classList.add("is-leaving");
    window.setTimeout(() => toast.remove(), 190);
  }, 3600);
}

function applySwitch() {
  if (!preview || preview.isBlocked || !isDirty()) return;

  state.crosspoints[activeDestination] = {
    sourceId: stagedSourceId,
    barsHold: stagedBarsHold
  };

  const finalLabel = preview.finalSource
    ? `${preview.finalSource.label} / ${preview.finalPort.id}`
    : "无源";
  const holdLabel = preview.barsHold ? "，彩条保持" : "";
  render();
  showToast(
    "交叉点已切换",
    `${activeDestination} 最终来源 ${finalLabel}${holdLabel}`
  );
}

els.destinationTabs.addEventListener("click", (event) => {
  const button = event.target.closest("[data-destination]");
  if (button) selectDestination(button.dataset.destination);
});

els.matrixScroll.addEventListener("click", (event) => {
  const cell = event.target.closest(".matrix-cell");
  if (cell) stageSource(cell.dataset.destination, cell.dataset.source);
});

els.sourceSelect.addEventListener("change", () => {
  stagedSourceId = els.sourceSelect.value;
  render();
});

els.barsHoldToggle.addEventListener("change", () => {
  stagedBarsHold = els.barsHoldToggle.checked;
  render();
});

els.applyButton.addEventListener("click", applySwitch);

els.rescanButton.addEventListener("click", () => {
  els.rescanButton.classList.add("is-spinning");
  render();
  const { resolutions, loops } = getCurrentState();
  const sourceless = Object.values(resolutions).filter(
    (result) => !result.finalSource
  ).length;
  showToast(
    "检测完成",
    `${loops.length} 条备份环，${sourceless} 路无源，${state.ports.filter((port) => !port.online).length} 个端口离线`
  );
  window.setTimeout(
    () => els.rescanButton.classList.remove("is-spinning"),
    480
  );
});

initSourceOptions();
updateClock();
window.setInterval(updateClock, 1000);
render();
