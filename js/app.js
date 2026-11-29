import {
  SCENE_SCHEMA,
  actionEvents,
  boundaryActions,
  boundaryEvents,
  categoryMeta,
  clipForFrame,
  createSampleScene,
  detectIssues,
  eventCrossesBoundary,
  eventSegments,
  formatSeconds,
  framesToTimecode,
  issueSummary,
  makeId,
  parseReplayJson,
  replayJson,
  sceneStats,
  spottingCsv,
  spottingRows,
} from "./model.js";

const STORAGE_KEY = "cutline.foley-spotting.scene.v1";
const $ = (selector, root = document) => root.querySelector(selector);
const $$ = (selector, root = document) => [...root.querySelectorAll(selector)];

const state = {
  scene: loadScene(),
  selected: null,
  activeTab: "review",
  matrixMode: 0,
  filter: "all",
  query: "",
  playheadFrame: 0,
  playing: false,
  muted: false,
  saveTimer: null,
  lastFrameTime: 0,
  triggeredEvents: new Set(),
  audioContext: null,
  issues: [],
};

const icons = {
  check: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m3 8 3 3 7-7"/></svg>',
  warning:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M8 2 1.5 13h13L8 2Z"/><path d="M8 6v3.5M8 11.5v.2"/></svg>',
  link: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6.5 9.5 9.5 6M5 7 3.5 8.5a2.5 2.5 0 0 0 3.5 3.5L8.5 11M11 9l1.5-1.5A2.5 2.5 0 0 0 9 4L7.5 5.5"/></svg>',
  music:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6 12V4l7-1v8"/><circle cx="4" cy="12" r="2"/><circle cx="11" cy="11" r="2"/></svg>',
  film: '<svg viewBox="0 0 16 16" aria-hidden="true"><rect x="2" y="3" width="12" height="10" rx="1.5"/><path d="M5 3v10M11 3v10M2 6h3m6 0h3M2 10h3m6 0h3"/></svg>',
  cut: '<svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="4" cy="4" r="2"/><circle cx="4" cy="12" r="2"/><path d="m5.5 5.5 8 7M13.5 3.5l-8 7"/></svg>',
  trash:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 5h10M6 5V3h4v2M4.5 5l.7 9h5.6l.7-9M6.5 7.5v4M9.5 7.5v4"/></svg>',
  focus:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M6 2H2v4M10 2h4v4M6 14H2v-4M10 14h4v-4"/></svg>',
  play: '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m5 3 8 5-8 5V3Z"/></svg>',
  close:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="m4 4 8 8m0-8-8 8"/></svg>',
  merge:
    '<svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 4h3l4 4h3M3 12h3l4-4M11 5l2 3-2 3"/></svg>',
};

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

function percent(frame) {
  return (clamp(frame, 0, state.scene.durationFrames) / state.scene.durationFrames) * 100;
}

function loadScene() {
  try {
    const stored = localStorage.getItem(STORAGE_KEY);
    if (stored) {
      return parseReplayJson(stored);
    }
  } catch (error) {
    console.warn("Could not restore local scene:", error);
  }
  return createSampleScene();
}

function persistScene() {
  state.scene.updatedAt = new Date().toISOString();
  try {
    localStorage.setItem(STORAGE_KEY, replayJson(state.scene));
  } catch (error) {
    console.warn("Could not persist local scene:", error);
  }
  const saveState = $("#save-state");
  saveState.classList.add("is-saving");
  $("span:last-child", saveState).textContent = "正在保存…";
  clearTimeout(state.saveTimer);
  state.saveTimer = setTimeout(() => {
    saveState.classList.remove("is-saving");
    $("span:last-child", saveState).textContent = "本地已保存";
  }, 420);
}

function renderAll({ keepPlayhead = true } = {}) {
  state.issues = detectIssues(state.scene);
  renderHeader();
  renderTimeline();
  renderTable();
  renderInspector();
  if (keepPlayhead) renderPlayhead();
}

function renderHeader() {
  const stats = sceneStats(state.scene);
  const summary = issueSummary(state.issues);
  $("#crumb-episode").textContent = state.scene.episode;
  $("#crumb-scene").textContent = state.scene.scene;
  $("#crumb-title").textContent = state.scene.title;
  $("#scene-code").textContent = state.scene.scene;
  $("#scene-name").textContent = state.scene.title;
  $("#scene-metrics").innerHTML = [
    [framesToTimecode(state.scene.durationFrames, state.scene.fps), "序列时长"],
    [`${stats.clipCount} / ${stats.boundaryCount}`, "片段 / 切点"],
    [`${stats.actionCount} × ${stats.eventCount}`, "动作 / 声音"],
    [`${stats.crossingCount}`, "跨切点声音"],
  ]
    .map(
      ([value, label]) =>
        `<div class="metric"><strong>${escapeHtml(value)}</strong><span>${escapeHtml(label)}</span></div>`,
    )
    .join("");

  const pill = $("#review-pill");
  const text =
    summary.total === 0
      ? "关系检查通过"
      : `${summary.total} 项需复核`;
  $("#review-pill-text").textContent = text;
  pill.classList.toggle("is-clear", summary.total === 0);
  $("#issue-tab-count").textContent = summary.total;
  $("#issue-tab-count").hidden = summary.total === 0;
}

function renderLegend() {
  const categories = [
    "footstep",
    "prop",
    "impact",
    "breath",
    "cloth",
    "ambience",
  ];
  $("#legend").innerHTML =
    categories
      .map((category) => {
        const meta = categoryMeta(category);
        return `<span class="legend-item"><i class="legend-swatch" style="--swatch:${meta.color}"></i>${meta.label}</span>`;
      })
      .join("") +
    '<span class="legend-item"><i class="legend-swatch is-outline"></i>孤立 / 重复</span>';
}

function renderTimeline() {
  renderLegend();
  const scene = state.scene;
  const issues = state.issues;
  const orphanActions = new Set(
    issues
      .filter((issue) => issue.type === "orphan-action")
      .map((issue) => issue.entityId),
  );
  const duplicateEvents = new Set();
  issues
    .filter((issue) => issue.type === "duplicate-trigger")
    .forEach((issue) => {
      duplicateEvents.add(issue.entityId);
      issue.relatedIds
        .filter((id) => scene.events.some((event) => event.id === id))
        .forEach((id) => duplicateEvents.add(id));
    });
  const eventIssueIds = new Set(
    issues
      .filter((issue) => issue.entityType === "event")
      .map((issue) => issue.entityId),
  );

  const ticks = [];
  const tickStep = scene.durationFrames > scene.fps * 20 ? scene.fps * 2 : scene.fps;
  for (let frame = 0; frame <= scene.durationFrames; frame += tickStep) {
    const major = frame % (tickStep * 2) === 0;
    ticks.push(
      `<i class="ruler-tick${major ? " is-major" : ""}" style="left:${percent(frame)}%"></i>`,
    );
    if (major) {
      ticks.push(
        `<span class="ruler-label" style="left:${percent(frame)}%">${Math.round(frame / scene.fps)}s</span>`,
      );
    }
  }
  $("#timeline-ruler").innerHTML = ticks.join("");

  $("#clip-track").innerHTML = scene.clips
    .map((clip, index) => {
      const active = state.playheadFrame >= clip.startFrame && state.playheadFrame < clip.endFrame;
      return `<button
        class="clip-block${active ? " is-active" : ""}"
        type="button"
        data-tone="${index + 1}"
        data-clip-id="${escapeHtml(clip.id)}"
        style="left:${percent(clip.startFrame)}%;width:${percent(clip.endFrame - clip.startFrame)}%"
        title="${escapeHtml(clip.shot)} · ${escapeHtml(clip.source)}"
      >
        <span class="clip-meta">
          <span class="clip-name">
            <strong>${escapeHtml(clip.shot)}</strong>
            <span>${escapeHtml(clip.label)}</span>
          </span>
          <span class="clip-time">${framesToTimecode(clip.endFrame - clip.startFrame, scene.fps).slice(3)}</span>
        </span>
      </button>`;
    })
    .join("");

  $("#action-track").innerHTML = scene.actions
    .map((action) => {
      const selected =
        state.selected?.type === "action" && state.selected.id === action.id;
      const orphan = orphanActions.has(action.id);
      return `<button
        class="action-marker${selected ? " is-selected" : ""}${orphan ? " is-orphan" : ""}"
        type="button"
        data-action-id="${escapeHtml(action.id)}"
        style="left:${percent(action.atFrame)}%"
        title="${escapeHtml(action.label)} · ${framesToTimecode(action.atFrame, scene.fps)}"
      >
        <span class="action-dot"></span>
        <span class="action-name">${escapeHtml(action.label)}</span>
      </button>`;
    })
    .join("");

  const laneEnds = [];
  const laneByEvent = new Map();
  [...scene.events]
    .sort((first, second) => first.startFrame - second.startFrame)
    .forEach((event) => {
      let lane = laneEnds.findIndex((end) => end <= event.startFrame);
      if (lane === -1) {
        lane = laneEnds.length;
        laneEnds.push(event.endFrame);
      } else {
        laneEnds[lane] = event.endFrame;
      }
      laneByEvent.set(event.id, lane);
    });

  $("#sound-track").innerHTML = scene.events
    .map((event) => {
      const meta = categoryMeta(event.category);
      const selected =
        state.selected?.type === "event" && state.selected.id === event.id;
      const crossing = scene.boundaries.some((boundary) =>
        eventCrossesBoundary(event, boundary),
      );
      const lane = laneByEvent.get(event.id) || 0;
      return `<button
        class="event-bar${selected ? " is-selected" : ""}${eventIssueIds.has(event.id) ? " has-issue" : ""}${duplicateEvents.has(event.id) ? " is-duplicate" : ""}${crossing ? " is-crossing" : ""}"
        type="button"
        data-event-id="${escapeHtml(event.id)}"
        style="--event-color:${meta.color};left:${percent(event.startFrame)}%;width:${percent(event.endFrame - event.startFrame)}%;top:${5 + lane * 27}px"
        title="${escapeHtml(event.label)} · ${framesToTimecode(event.startFrame, scene.fps)} → ${framesToTimecode(event.endFrame, scene.fps)}"
      >
        <span class="event-label">${escapeHtml(event.label)}</span>
        <span class="event-duration">${formatSeconds(event.endFrame - event.startFrame, scene.fps, 1)}</span>
      </button>`;
    })
    .join("");

  let boundaryLayer = $("#boundary-layer");
  if (!boundaryLayer) {
    boundaryLayer = document.createElement("div");
    boundaryLayer.className = "boundary-layer";
    boundaryLayer.id = "boundary-layer";
    $("#timeline").append(boundaryLayer);
  }
  boundaryLayer.innerHTML = scene.boundaries
    .map((boundary) => {
      const selected =
        state.selected?.type === "boundary" && state.selected.id === boundary.id;
      return `<button
        class="boundary-line${selected ? " is-selected" : ""}"
        type="button"
        data-boundary-id="${escapeHtml(boundary.id)}"
        style="left:${percent(boundary.atFrame)}%"
        aria-label="${escapeHtml(boundary.name)}，${framesToTimecode(boundary.atFrame, scene.fps)}"
      >
        <span class="boundary-tag">${escapeHtml(boundary.name)}</span>
      </button>`;
    })
    .join("");
}

function renderPlayhead() {
  const timeline = $("#timeline");
  if (!timeline) return;
  const width = Math.max(0, timeline.clientWidth - 108);
  const left = 96 + width * (state.playheadFrame / state.scene.durationFrames);
  $("#playhead").style.left = `${left}px`;
  $("#timecode-readout").textContent = framesToTimecode(
    state.playheadFrame,
    state.scene.fps,
  );
  const displayFrame = Math.round(state.playheadFrame);
  $("#frame-readout").textContent = `F ${String(displayFrame).padStart(3, "0")} / ${state.scene.durationFrames}`;
  const clip = clipForFrame(state.scene, state.playheadFrame);
  $$(".clip-block").forEach((block) => {
    block.classList.toggle("is-active", block.dataset.clipId === clip?.id);
  });
}

function seekFrame(frame, { render = true } = {}) {
  state.playheadFrame = clamp(
    Math.round(frame),
    0,
    state.scene.durationFrames,
  );
  if (render) renderPlayhead();
}

function togglePlayback() {
  if (state.playing) {
    stopPlayback();
  } else {
    startPlayback();
  }
}

function startPlayback() {
  if (state.playheadFrame >= state.scene.durationFrames) {
    seekFrame(0);
  }
  ensureAudioContext();
  state.playing = true;
  state.lastFrameTime = performance.now();
  state.triggeredEvents.clear();
  state.scene.events
    .filter((event) => event.startFrame === state.playheadFrame)
    .forEach((event) => {
      state.triggeredEvents.add(event.id);
      playCueSound(event);
    });
  $("#btn-play").classList.add("is-playing");
  $("#btn-play").setAttribute("aria-label", "暂停");
  requestAnimationFrame(playbackTick);
}

function stopPlayback() {
  state.playing = false;
  state.triggeredEvents.clear();
  $("#btn-play").classList.remove("is-playing");
  $("#btn-play").setAttribute("aria-label", "播放");
}

function playbackTick(timestamp) {
  if (!state.playing) return;
  const deltaSeconds = Math.max(0, (timestamp - state.lastFrameTime) / 1000);
  state.lastFrameTime = timestamp;
  const previous = state.playheadFrame;
  const next = Math.min(
    state.scene.durationFrames,
    previous + deltaSeconds * state.scene.fps,
  );
  state.playheadFrame = next;

  state.scene.events.forEach((event) => {
    if (
      !state.triggeredEvents.has(event.id) &&
      event.startFrame > previous &&
      event.startFrame <= next
    ) {
      state.triggeredEvents.add(event.id);
      playCueSound(event);
    }
  });

  renderPlayhead();
  if (next >= state.scene.durationFrames) {
    stopPlayback();
    return;
  }
  requestAnimationFrame(playbackTick);
}

function ensureAudioContext() {
  if (state.muted) return null;
  if (!state.audioContext) {
    const AudioContext = window.AudioContext || window.webkitAudioContext;
    if (!AudioContext) return null;
    state.audioContext = new AudioContext();
  }
  if (state.audioContext.state === "suspended") {
    state.audioContext.resume();
  }
  return state.audioContext;
}

function playCueSound(event) {
  if (state.muted || event.category === "ambience") return;
  const audio = ensureAudioContext();
  if (!audio) return;
  const now = audio.currentTime;
  const gain = audio.createGain();
  const level = Math.pow(10, (Math.max(-30, event.gainDb ?? -6) + 12) / 20) * 0.09;
  gain.gain.setValueAtTime(0.0001, now);
  gain.gain.exponentialRampToValueAtTime(Math.max(0.001, level), now + 0.012);
  gain.gain.exponentialRampToValueAtTime(0.0001, now + 0.34);
  gain.connect(audio.destination);

  if (event.category === "impact" || event.category === "prop") {
    const oscillator = audio.createOscillator();
    oscillator.type = event.category === "impact" ? "sine" : "triangle";
    oscillator.frequency.setValueAtTime(
      event.category === "impact" ? 75 : 190,
      now,
    );
    oscillator.frequency.exponentialRampToValueAtTime(
      event.category === "impact" ? 42 : 105,
      now + 0.16,
    );
    oscillator.connect(gain);
    oscillator.start(now);
    oscillator.stop(now + 0.36);
    return;
  }

  const duration = event.category === "breath" ? 0.42 : 0.24;
  const buffer = audio.createBuffer(1, audio.sampleRate * duration, audio.sampleRate);
  const samples = buffer.getChannelData(0);
  for (let index = 0; index < samples.length; index += 1) {
    const falloff = 1 - index / samples.length;
    samples[index] = (Math.random() * 2 - 1) * falloff;
  }
  const source = audio.createBufferSource();
  const filter = audio.createBiquadFilter();
  filter.type = event.category === "footstep" ? "lowpass" : "bandpass";
  filter.frequency.value =
    event.category === "footstep" ? 600 : event.category === "breath" ? 900 : 1800;
  filter.Q.value = event.category === "cloth" ? 0.7 : 0.45;
  source.buffer = buffer;
  source.connect(filter);
  filter.connect(gain);
  source.start(now);
}

function selectEntity(type, id, { tab = "detail", seek = false } = {}) {
  state.selected = { type, id };
  state.activeTab = tab;
  if (seek) {
    const entity =
      type === "event"
        ? state.scene.events.find((item) => item.id === id)
        : type === "action"
          ? state.scene.actions.find((item) => item.id === id)
          : state.scene.boundaries.find((item) => item.id === id);
    if (entity) seekFrame(entity.startFrame ?? entity.atFrame);
  }
  renderTimeline();
  renderTable();
  renderInspector();
  renderTabs();
}

function renderTabs() {
  $$("#inspector-tabs button").forEach((button) => {
    button.classList.toggle("is-active", button.dataset.tab === state.activeTab);
  });
}

function renderTable() {
  const rows = spottingRows(state.scene);
  const eventById = new Map(state.scene.events.map((event) => [event.id, event]));
  const query = state.query.trim().toLocaleLowerCase();
  const filtered = rows.filter((row) => {
    const event = eventById.get(row.eventId);
    const crossing =
      Boolean(row.crossedBoundaryIds) ||
      state.scene.boundaries.some((boundary) =>
        eventCrossesBoundary(event, boundary),
      );
    if (state.filter === "crossing" && !crossing) return false;
    if (state.filter === "review" && !row.reviewFlags) return false;
    if (!query) return true;
    return [row.event, row.shot, row.actionNames, row.notes, row.cueId]
      .join(" ")
      .toLocaleLowerCase()
      .includes(query);
  });

  $("#row-count").textContent = String(rows.length);
  $("#table-summary").textContent = `${rows.length} 条 conform 行 · ${state.scene.events.length} 个声音事件`;

  if (filtered.length === 0) {
    $("#spotting-body").innerHTML =
      '<tr class="empty-row"><td colspan="7">没有符合当前筛选条件的 cue。</td></tr>';
    return;
  }

  $("#spotting-body").innerHTML = filtered
    .map((row) => {
      const event = eventById.get(row.eventId);
      const meta = categoryMeta(row.categoryKey);
      const selected =
        state.selected?.type === "event" &&
        state.selected.id === row.eventId;
      const crossing =
        Boolean(row.crossedBoundaryIds) ||
        state.scene.boundaries.some((boundary) =>
          eventCrossesBoundary(event, boundary),
        );
      const flags = row.reviewFlags.split(",").filter(Boolean);
      const duplicate = flags.includes("duplicate-trigger");
      const statusClass = duplicate
        ? "is-review"
        : flags.length > 0
          ? "is-review"
          : crossing
            ? "is-crossing"
            : "";
      const statusText = duplicate
        ? "重复触发"
        : flags.length > 0
          ? "需复核"
          : crossing
            ? "跨切点"
            : "已关联";
      return `<tr
        class="${selected ? "is-selected " : ""}${crossing ? "is-crossing-row" : ""}"
        data-event-id="${escapeHtml(row.eventId)}"
        data-cue-id="${escapeHtml(row.cueId)}"
        tabindex="0"
      >
        <td><span class="cue-code">${escapeHtml(row.cueId)}</span></td>
        <td><span class="shot-label">${escapeHtml(row.shot)}</span></td>
        <td>
          <span class="event-cell">
            <i class="event-cell-dot" style="--event-color:${meta.color};background:${meta.color}"></i>
            <span class="event-cell-copy">
              <strong>${escapeHtml(row.event)}</strong>
              <small>${escapeHtml(meta.label)}</small>
            </span>
          </span>
        </td>
        <td><span class="tc-cell">${escapeHtml(row.clipInTc)}</span></td>
        <td><span class="tc-cell">${escapeHtml(row.clipOutTc)}</span></td>
        <td><span class="action-cell">${escapeHtml(row.actionNames || "—")}</span></td>
        <td><span class="status-badge ${statusClass}">${statusText}</span></td>
      </tr>`;
    })
    .join("");
}

function renderInspector() {
  renderTabs();
  if (state.activeTab === "review") {
    renderReviewInspector();
  } else if (state.activeTab === "matrix") {
    renderMatrixInspector();
  } else {
    renderDetailInspector();
  }
}

function renderReviewInspector() {
  const summary = issueSummary(state.issues);
  const score = clamp(
    100 - summary.errors * 24 - summary.warnings * 9 - summary.infos * 3,
    0,
    100,
  );
  const clear = summary.total === 0;
  const issueActions = {
    "orphan-action": [
      ["create-sound", "补声音", "is-accent"],
      ["locate", "定位", ""],
    ],
    "orphan-event": [
      ["link-event", "关联动作", "is-accent"],
      ["locate", "定位", ""],
    ],
    "duplicate-trigger": [
      ["merge", "合并重复", "is-danger"],
      ["locate", "比较", ""],
    ],
    "boundary-mismatch": [["fix-boundary", "清理切点关系", ""]],
    "undeclared-crossing": [["add-boundary", "登记跨切点", "is-accent"]],
    "invalid-range": [["edit-entity", "修正区间", "is-accent"]],
    "dangling-link": [["cleanup-link", "清理无效关系", ""]],
  };
  const issueCode = (issue) =>
    issue.type
      .split("-")
      .map((part) => part[0])
      .join("")
      .toUpperCase();

  $("#inspector-body").innerHTML = `
    <div class="review-hero${clear ? " is-clear" : ""}">
      <div class="review-hero-top">
        <div>
          <h3>${clear ? "所有关系已闭合" : "关系需要一次复核"}</h3>
          <p>${clear ? "画面动作、声音事件与切点均已有有效连接。" : `${summary.errors} 个错误 · ${summary.warnings} 个孤立提醒，建议在导出前处理。`}</p>
        </div>
        <div class="score-ring"><span>${score}%</span></div>
      </div>
      <div class="review-stats">
        <div class="review-stat is-error"><strong>${summary.errors}</strong><span>重复 / 断链</span></div>
        <div class="review-stat is-warning"><strong>${summary.warnings}</strong><span>孤立对象</span></div>
        <div class="review-stat"><strong>${state.scene.boundaries.length}</strong><span>切点已登记</span></div>
      </div>
    </div>
    <div class="section-heading">
      <span>REVIEW QUEUE</span>
      <small>${summary.total} 项</small>
    </div>
    <div class="issue-list">
      ${
        clear
          ? '<div class="empty-issues">关系图已闭合。<br>新的孤立或重复触发会出现在这里。</div>'
          : state.issues
              .map((issue) => {
                const actions = issueActions[issue.type] || [["locate", "定位", ""]];
                return `<article
                  class="issue-card"
                  data-issue-id="${escapeHtml(issue.id)}"
                  data-entity-type="${escapeHtml(issue.entityType)}"
                  data-entity-id="${escapeHtml(issue.entityId)}"
                  data-severity="${escapeHtml(issue.severity)}"
                >
                  <div class="issue-top">
                    <span class="issue-icon">${icons.warning}</span>
                    <span class="issue-label">${escapeHtml(issue.label)}</span>
                    <span class="issue-code">${issueCode(issue)}</span>
                  </div>
                  <p class="issue-message">${escapeHtml(issue.message)}</p>
                  <div class="issue-actions">
                    ${actions
                      .map(
                        ([action, label, className]) =>
                          `<button class="mini-btn ${className}" type="button" data-issue-action="${action}" data-issue-id="${escapeHtml(issue.id)}">${label}</button>`,
                      )
                      .join("")}
                  </div>
                </article>`;
              })
              .join("")
      }
    </div>
    <div class="review-rule">
      <strong>检测规则</strong>
      <p>孤立：动作没有事件、事件没有动作、切点没有任何关联。重复：同一动作下，同名同类的两条事件在时间上重叠。跨切点声音应在事件与切点两侧同时登记。</p>
    </div>`;
}

function matrixConfiguration() {
  const modes = [
    {
      key: "action-event",
      title: "画面动作 ↔ 声音事件",
      description: "一次动作可以触发多条声音，一条持续声音也可以服务多个动作。",
      rows: state.scene.actions,
      columns: state.scene.events,
      rowColor: (row) => categoryMeta(row.kind).color,
      columnMeta: (column) => categoryMeta(column.category),
      checked: (row, column) => column.actionIds.includes(row.id),
    },
    {
      key: "action-boundary",
      title: "画面动作 ↔ 片段边界",
      description: "标记动作是否落在切点两侧的衔接处，便于后期对动作切。",
      rows: state.scene.actions,
      columns: state.scene.boundaries,
      rowColor: (row) => categoryMeta(row.kind).color,
      columnMeta: (column) => ({ color: "#f0b25c", label: column.note }),
      checked: (row, column) => row.boundaryIds.includes(column.id),
    },
    {
      key: "event-boundary",
      title: "声音事件 ↔ 片段边界",
      description: "跨切点持续的声音必须登记边界，导出时会拆成可回灌的 conform 行。",
      rows: state.scene.events,
      columns: state.scene.boundaries,
      rowColor: (row) => categoryMeta(row.category).color,
      columnMeta: (column) => ({ color: "#f0b25c", label: column.note }),
      checked: (row, column) => row.boundaryIds.includes(column.id),
    },
  ];
  return modes;
}

function renderMatrixInspector() {
  const modes = matrixConfiguration();
  state.matrixMode = clamp(state.matrixMode, 0, modes.length - 1);
  const mode = modes[state.matrixMode];
  const relationshipCount = mode.rows.reduce(
    (sum, row) =>
      sum + mode.columns.filter((column) => mode.checked(row, column)).length,
    0,
  );
  const abbreviation = (id) => id.replace("-", "").toUpperCase().slice(0, 4);

  $("#inspector-body").innerHTML = `
    <p class="matrix-intro">勾选即建立双向关系并自动保存。矩阵是唯一关系源，时间线与导出结果会立即重算。</p>
    <div class="matrix-switcher">
      ${modes
        .map((item, index) => {
          const count = item.rows.reduce(
            (sum, row) =>
              sum +
              item.columns.filter((column) => item.checked(row, column)).length,
            0,
          );
          return `<button type="button" class="${index === state.matrixMode ? "is-active" : ""}" data-matrix-mode="${index}">
            <span>${escapeHtml(item.title)}</span>
            <span class="matrix-count">${count}</span>
          </button>`;
        })
        .join("")}
    </div>
    <div class="section-heading">
      <span>${escapeHtml(mode.title)}</span>
      <small>${relationshipCount} 条关系</small>
    </div>
    <div class="matrix-scroll">
      <table class="relation-matrix" aria-label="${escapeHtml(mode.title)}关系矩阵">
        <thead>
          <tr>
            <th class="row-head">${mode.key === "event-boundary" ? "EVENT" : "ACTION"}</th>
            ${mode.columns
              .map(
                (column) =>
                  `<th title="${escapeHtml(column.label || column.name || column.id)}">${escapeHtml(abbreviation(column.id))}</th>`,
              )
              .join("")}
          </tr>
        </thead>
        <tbody>
          ${mode.rows
            .map((row) => {
              const color = mode.rowColor(row);
              return `<tr>
                <td class="row-head" title="${escapeHtml(row.label)}">
                  <i class="row-kind" style="--row-color:${color}"></i>${escapeHtml(row.label)}
                </td>
                ${mode.columns
                  .map((column) => {
                    const checked = mode.checked(row, column);
                    const meta = mode.columnMeta(column);
                    return `<td>
                      <button
                        class="relation-check${checked ? " is-checked" : ""}${mode.key === "event-boundary" ? " is-teal" : ""}"
                        type="button"
                        data-relation="${mode.key}"
                        data-row-id="${escapeHtml(row.id)}"
                        data-column-id="${escapeHtml(column.id)}"
                        aria-pressed="${checked}"
                        title="${escapeHtml(row.label)} ↔ ${escapeHtml(column.label || column.name || meta.label || column.id)}"
                      >${checked ? icons.check : ""}</button>
                    </td>`;
                  })
                  .join("")}
              </tr>`;
            })
            .join("")}
        </tbody>
      </table>
    </div>
    <p class="matrix-intro" style="margin-top:13px;margin-bottom:0">${escapeHtml(mode.description)}</p>
    <div class="matrix-legend">
      <span><i></i>已有关系</span>
      <span><i class="is-empty"></i>点击建立</span>
      <span>${mode.columns.length} 个关联对象</span>
    </div>`;
}

function relationChip(label, { type, id, color = "#6f7a7b" } = {}) {
  if (!type) {
    return `<span class="relation-chip" style="--chip-color:${color}">${escapeHtml(label)}</span>`;
  }
  return `<button class="relation-chip" type="button" data-select-type="${type}" data-select-id="${escapeHtml(id)}" style="--chip-color:${color}">${escapeHtml(label)}</button>`;
}

function renderDetailInspector() {
  const selected = state.selected;
  const event =
    selected?.type === "event"
      ? state.scene.events.find((item) => item.id === selected.id)
      : null;
  const action =
    selected?.type === "action"
      ? state.scene.actions.find((item) => item.id === selected.id)
      : null;
  const boundary =
    selected?.type === "boundary"
      ? state.scene.boundaries.find((item) => item.id === selected.id)
      : null;

  if (!event && !action && !boundary) {
    $("#inspector-body").innerHTML = `
      <div class="detail-empty">
        <span class="detail-empty-mark">${icons.focus}</span>
        <strong>选择一个条目</strong>
        <p>点击时间线中的动作、声音或切点，查看跨片段关系与可编辑字段。</p>
        <button class="mini-btn is-accent" type="button" data-detail-action="open-matrix" style="margin-top:16px">打开关系矩阵</button>
      </div>`;
    return;
  }

  if (event) {
    renderEventDetail(event);
  } else if (action) {
    renderActionDetail(action);
  } else {
    renderBoundaryDetail(boundary);
  }
}

function renderEventDetail(event) {
  const meta = categoryMeta(event.category);
  const segments = eventSegments(state.scene, event);
  const actions = event.actionIds
    .map((id) => state.scene.actions.find((action) => action.id === id))
    .filter(Boolean);
  const boundaries = event.boundaryIds
    .map((id) => state.scene.boundaries.find((boundary) => boundary.id === id))
    .filter(Boolean);
  const clipping = state.scene.boundaries.filter((boundary) =>
    eventCrossesBoundary(event, boundary),
  );
  const wave = Array.from({ length: 42 }, (_, index) => {
    const code = event.label.charCodeAt(index % event.label.length) || 9;
    return 3 + ((code * (index + 5) * 17) % 34);
  });

  $("#inspector-body").innerHTML = `
    <div class="detail-card" style="--entity-color:${meta.color}">
      <div class="detail-top">
        <div>
          <span class="entity-type">${escapeHtml(meta.label)} · SOUND EVENT</span>
          <h3>${escapeHtml(event.label)}</h3>
        </div>
        <span class="detail-id">${escapeHtml(event.id.toUpperCase())}</span>
      </div>
      <div class="detail-facts">
        <div class="detail-fact"><span>IN / 序列</span><strong>${framesToTimecode(event.startFrame, state.scene.fps)}</strong></div>
        <div class="detail-fact"><span>OUT / 序列</span><strong>${framesToTimecode(event.endFrame, state.scene.fps)}</strong></div>
        <div class="detail-fact"><span>时长</span><strong>${framesToTimecode(event.endFrame - event.startFrame, state.scene.fps)}</strong></div>
        <div class="detail-fact"><span>层 / 增益</span><strong>${escapeHtml(event.layer)} · ${event.gainDb} dB</strong></div>
        <div class="detail-fact"><span>覆盖片段</span><strong>${segments.map((segment) => segment.clip.shot).join(" / ")}</strong></div>
        <div class="detail-fact"><span>跨切点</span><strong>${clipping.length ? clipping.map((item) => item.name).join(" / ") : "否"}</strong></div>
      </div>
      <div class="wave-preview" aria-hidden="true">
        ${wave.map((height) => `<i style="height:${height}px"></i>`).join("")}
      </div>
      <p class="detail-note">${escapeHtml(event.notes || "无备注")}</p>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>画面动作 · ${actions.length}</strong>
        <button type="button" data-field-action="link-actions">编辑关联</button>
      </div>
      <div class="relation-chips">
        ${actions.length
          ? actions
              .map((action) =>
                relationChip(action.label, {
                  type: "action",
                  id: action.id,
                  color: categoryMeta(action.kind).color,
                }),
              )
              .join("")
          : '<span class="relation-empty">尚未绑定动作</span>'}
      </div>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>片段边界 · ${boundaries.length}</strong>
        <button type="button" data-field-action="link-boundaries">编辑关联</button>
      </div>
      <div class="relation-chips">
        ${boundaries.length
          ? boundaries
              .map((item) =>
                relationChip(item.name, {
                  type: "boundary",
                  id: item.id,
                  color: "#f0b25c",
                }),
              )
              .join("")
          : '<span class="relation-empty">未登记跨切点</span>'}
      </div>
    </div>
    <div class="detail-actions">
      <button class="mini-btn is-accent" type="button" data-detail-action="audition">${icons.play} 试听</button>
      <button class="mini-btn" type="button" data-detail-action="edit">编辑</button>
      <button class="mini-btn is-danger" type="button" data-detail-action="delete">删除</button>
    </div>`;
}

function renderActionDetail(action) {
  const events = actionEvents(state.scene, action.id);
  const boundaries = action.boundaryIds
    .map((id) => state.scene.boundaries.find((boundary) => boundary.id === id))
    .filter(Boolean);
  const clip = state.scene.clips.find((item) => item.id === action.clipId);
  const color = categoryMeta(action.kind).color;
  $("#inspector-body").innerHTML = `
    <div class="detail-card" style="--entity-color:${color}">
      <div class="detail-top">
        <div>
          <span class="entity-type">${escapeHtml(categoryMeta(action.kind).label)} · PICTURE ACTION</span>
          <h3>${escapeHtml(action.label)}</h3>
        </div>
        <span class="detail-id">${escapeHtml(action.id.toUpperCase())}</span>
      </div>
      <div class="detail-facts">
        <div class="detail-fact"><span>画面时刻</span><strong>${framesToTimecode(action.atFrame, state.scene.fps)}</strong></div>
        <div class="detail-fact"><span>片段 / 镜头</span><strong>${escapeHtml(clip?.shot || action.clipId)}</strong></div>
        <div class="detail-fact"><span>角色</span><strong>${escapeHtml(action.character || "—")}</strong></div>
        <div class="detail-fact"><span>声音事件</span><strong>${events.length} 条</strong></div>
      </div>
      <p class="detail-note">${escapeHtml(clip?.label || "未找到所属片段")} · ${escapeHtml(clip?.source || "")}</p>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>触发声音 · ${events.length}</strong>
        <button type="button" data-field-action="create-event">补声音</button>
      </div>
      <div class="relation-chips">
        ${events.length
          ? events
              .map((event) =>
                relationChip(event.label, {
                  type: "event",
                  id: event.id,
                  color: categoryMeta(event.category).color,
                }),
              )
              .join("")
          : '<span class="relation-empty">孤立动作，尚未绑定声音</span>'}
      </div>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>相邻切点 · ${boundaries.length}</strong>
        <button type="button" data-field-action="link-action-boundaries">编辑关联</button>
      </div>
      <div class="relation-chips">
        ${boundaries.length
          ? boundaries
              .map((item) =>
                relationChip(item.name, {
                  type: "boundary",
                  id: item.id,
                  color: "#f0b25c",
                }),
              )
              .join("")
          : '<span class="relation-empty">未关联切点</span>'}
      </div>
    </div>
    <div class="detail-actions">
      <button class="mini-btn is-accent" type="button" data-detail-action="create-event">${icons.music} 补声音</button>
      <button class="mini-btn" type="button" data-detail-action="edit">编辑</button>
      <button class="mini-btn is-danger" type="button" data-detail-action="delete">删除</button>
    </div>`;
}

function renderBoundaryDetail(boundary) {
  const fromClip = state.scene.clips.find(
    (clip) => clip.id === boundary.fromClipId,
  );
  const toClip = state.scene.clips.find((clip) => clip.id === boundary.toClipId);
  const events = boundaryEvents(state.scene, boundary.id);
  const actions = boundaryActions(state.scene, boundary.id);
  const explicitCount = events.filter((event) =>
    event.boundaryIds.includes(boundary.id),
  ).length;
  $("#inspector-body").innerHTML = `
    <div class="detail-card" style="--entity-color:#f0b25c">
      <div class="detail-top">
        <div>
          <span class="entity-type">CLIP BOUNDARY · CUT</span>
          <h3>${escapeHtml(boundary.name)}</h3>
        </div>
        <span class="detail-id">${escapeHtml(boundary.id.toUpperCase())}</span>
      </div>
      <div class="detail-facts">
        <div class="detail-fact"><span>切点时刻</span><strong>${framesToTimecode(boundary.atFrame, state.scene.fps)}</strong></div>
        <div class="detail-fact"><span>切点帧</span><strong>F ${boundary.atFrame}</strong></div>
        <div class="detail-fact"><span>切出镜头</span><strong>${escapeHtml(fromClip?.shot || boundary.fromClipId)}</strong></div>
        <div class="detail-fact"><span>切入镜头</span><strong>${escapeHtml(toClip?.shot || boundary.toClipId)}</strong></div>
        <div class="detail-fact"><span>跨切点声音</span><strong>${events.length} 条 / 登记 ${explicitCount}</strong></div>
        <div class="detail-fact"><span>关联动作</span><strong>${actions.length} 个</strong></div>
      </div>
      <p class="detail-note">${escapeHtml(boundary.note || "无切点备注")}</p>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>跨切点声音 · ${events.length}</strong>
        <button type="button" data-field-action="create-boundary-event">补跨切点声音</button>
      </div>
      <div class="relation-chips">
        ${events.length
          ? events
              .map((event) =>
                relationChip(
                  `${event.label}${event.boundaryIds.includes(boundary.id) ? " · 已登记" : " · 未登记"}`,
                  {
                    type: "event",
                    id: event.id,
                    color: categoryMeta(event.category).color,
                  },
                ),
              )
              .join("")
          : '<span class="relation-empty">没有声音跨过此切点</span>'}
      </div>
    </div>
    <div class="relation-block">
      <div class="relation-block-head">
        <strong>关联画面动作 · ${actions.length}</strong>
        <button type="button" data-field-action="open-matrix-boundary">关系矩阵</button>
      </div>
      <div class="relation-chips">
        ${actions.length
          ? actions
              .map((action) =>
                relationChip(action.label, {
                  type: "action",
                  id: action.id,
                  color: categoryMeta(action.kind).color,
                }),
              )
              .join("")
          : '<span class="relation-empty">没有动作登记在此切点</span>'}
      </div>
    </div>
    <div class="detail-actions">
      <button class="mini-btn is-accent" type="button" data-detail-action="create-boundary-event">${icons.music} 新建跨切点声音</button>
      <button class="mini-btn" type="button" data-detail-action="open-matrix">关系矩阵</button>
    </div>`;
}

function commitMutation(message) {
  state.issues = detectIssues(state.scene);
  persistScene();
  renderAll();
  if (message) showToast(message);
}

function findIssue(issueId) {
  return state.issues.find((issue) => issue.id === issueId);
}

function toggleRelation(key, rowId, columnId) {
  if (key === "action-event") {
    const event = state.scene.events.find((item) => item.id === columnId);
    if (!event) return;
    if (event.actionIds.includes(rowId)) {
      event.actionIds = event.actionIds.filter((id) => id !== rowId);
    } else {
      event.actionIds.push(rowId);
    }
  } else if (key === "action-boundary") {
    const action = state.scene.actions.find((item) => item.id === rowId);
    if (!action) return;
    if (action.boundaryIds.includes(columnId)) {
      action.boundaryIds = action.boundaryIds.filter((id) => id !== columnId);
    } else {
      action.boundaryIds.push(columnId);
    }
  } else if (key === "event-boundary") {
    const event = state.scene.events.find((item) => item.id === rowId);
    if (!event) return;
    if (event.boundaryIds.includes(columnId)) {
      event.boundaryIds = event.boundaryIds.filter((id) => id !== columnId);
    } else {
      event.boundaryIds.push(columnId);
    }
  }
  commitMutation();
}

function handleIssueAction(issueId, action) {
  const issue = findIssue(issueId);
  if (!issue) return;
  const entity =
    issue.entityType === "action"
      ? state.scene.actions.find((item) => item.id === issue.entityId)
      : issue.entityType === "event"
        ? state.scene.events.find((item) => item.id === issue.entityId)
        : state.scene.boundaries.find((item) => item.id === issue.entityId);

  if (action === "locate") {
    selectEntity(issue.entityType, issue.entityId, { tab: "detail", seek: true });
  } else if (action === "create-sound") {
    openEventModal({ prefill: { actionId: issue.entityId } });
  } else if (action === "link-event") {
    openEventLinksModal(issue.entityId);
  } else if (action === "merge") {
    openMergeModal(issue);
  } else if (action === "fix-boundary") {
    const boundaryId = issue.relatedIds[0];
    if (entity && boundaryId) {
      entity.boundaryIds = entity.boundaryIds.filter((id) => id !== boundaryId);
      commitMutation("已移除未跨切的切点关系");
    }
  } else if (action === "add-boundary") {
    const boundaryId = issue.relatedIds[0];
    if (entity && boundaryId && !entity.boundaryIds.includes(boundaryId)) {
      entity.boundaryIds.push(boundaryId);
      commitMutation("已登记跨切点关系");
    }
  } else if (action === "edit-entity") {
    if (issue.entityType === "event") openEventModal({ event: entity });
    if (issue.entityType === "action") openActionModal({ action: entity });
  } else if (action === "cleanup-link") {
    cleanIssueLink(issue);
  }
}

function cleanIssueLink(issue) {
  if (issue.entityType === "event") {
    const event = state.scene.events.find((item) => item.id === issue.entityId);
    if (!event) return;
    const validActions = new Set(state.scene.actions.map((item) => item.id));
    const validBoundaries = new Set(
      state.scene.boundaries.map((item) => item.id),
    );
    event.actionIds = event.actionIds.filter((id) => validActions.has(id));
    event.boundaryIds = event.boundaryIds.filter((id) =>
      validBoundaries.has(id),
    );
    commitMutation("已清理无效关系");
  } else if (issue.entityType === "action") {
    const action = state.scene.actions.find((item) => item.id === issue.entityId);
    if (!action) return;
    const validBoundaries = new Set(
      state.scene.boundaries.map((item) => item.id),
    );
    action.boundaryIds = action.boundaryIds.filter((id) =>
      validBoundaries.has(id),
    );
    commitMutation("已清理无效关系");
  }
}

function deleteEvent(eventId) {
  const event = state.scene.events.find((item) => item.id === eventId);
  if (!event) return;
  openConfirmModal({
    title: "删除声音事件？",
    message: `“${event.label}”及其全部动作、切点关系将被移除。此操作会立即影响 spotting 表。`,
    confirmLabel: "删除事件",
    onConfirm: () => {
      state.scene.events = state.scene.events.filter((item) => item.id !== eventId);
      if (state.selected?.id === eventId) state.selected = null;
      closeModal();
      commitMutation("声音事件已删除");
    },
  });
}

function deleteAction(actionId) {
  const action = state.scene.actions.find((item) => item.id === actionId);
  if (!action) return;
  openConfirmModal({
    title: "删除画面动作？",
    message: `“${action.label}”将从所有关联声音中解绑。声音事件本身会保留。`,
    confirmLabel: "删除动作",
    onConfirm: () => {
      state.scene.actions = state.scene.actions.filter(
        (item) => item.id !== actionId,
      );
      state.scene.events.forEach((event) => {
        event.actionIds = event.actionIds.filter((id) => id !== actionId);
      });
      if (state.selected?.id === actionId) state.selected = null;
      closeModal();
      commitMutation("画面动作已删除");
    },
  });
}

function showToast(message, tone = "success") {
  const toast = document.createElement("div");
  toast.className = `toast${tone === "error" ? " is-error" : tone === "warning" ? " is-warning" : ""}`;
  toast.textContent = message;
  $("#toast-region").append(toast);
  setTimeout(() => {
    toast.classList.add("is-leaving");
    setTimeout(() => toast.remove(), 200);
  }, 2600);
}

function openModal({ kicker, title, body, footer, onReady }) {
  $("#modal-kicker").textContent = kicker;
  $("#modal-title").textContent = title;
  $("#modal-body").innerHTML = body;
  $("#modal-footer").innerHTML = footer;
  $("#modal-backdrop").hidden = false;
  requestAnimationFrame(() => {
    const firstField = $("#modal-body input, #modal-body select, #modal-body textarea");
    firstField?.focus();
    onReady?.();
  });
}

function closeModal() {
  $("#modal-backdrop").hidden = true;
  $("#modal-body").innerHTML = "";
  $("#modal-footer").innerHTML = "";
}

function categoryOptions(selected) {
  return ["footstep", "prop", "impact", "breath", "cloth", "ambience"]
    .map((category) => {
      const meta = categoryMeta(category);
      return `<option value="${category}"${category === selected ? " selected" : ""}>${meta.label} · ${category}</option>`;
    })
    .join("");
}

function actionCheckboxes(checkedIds = []) {
  if (state.scene.actions.length === 0) {
    return '<span class="relation-empty">暂无动作，请先创建画面动作。</span>';
  }
  return state.scene.actions
    .map(
      (action) => `<label class="check-pill">
        <input type="checkbox" name="actionIds" value="${escapeHtml(action.id)}"${checkedIds.includes(action.id) ? " checked" : ""}>
        ${escapeHtml(action.label)}
      </label>`,
    )
    .join("");
}

function boundaryCheckboxes(checkedIds = []) {
  if (state.scene.boundaries.length === 0) {
    return '<span class="relation-empty">暂无片段边界。</span>';
  }
  return state.scene.boundaries
    .map(
      (boundary) => `<label class="check-pill">
        <input type="checkbox" name="boundaryIds" value="${escapeHtml(boundary.id)}"${checkedIds.includes(boundary.id) ? " checked" : ""}>
        ${escapeHtml(boundary.name)} · ${framesToTimecode(boundary.atFrame, state.scene.fps)}
      </label>`,
    )
    .join("");
}

function bindFramePreview(formId = "modal-form") {
  const form = document.getElementById(formId);
  if (!form) return;
  ["startFrame", "endFrame"].forEach((name) => {
    const input = form.elements.namedItem(name);
    if (!input) return;
    const output = form.querySelector(`[data-tc-for="${name}"]`);
    const update = () => {
      if (output) {
        output.textContent = framesToTimecode(Number(input.value) || 0, state.scene.fps);
      }
    };
    input.addEventListener("input", update);
    update();
  });
}

function openEventModal({ event = null, prefill = {} } = {}) {
  const editing = Boolean(event);
  const action = prefill.actionId
    ? state.scene.actions.find((item) => item.id === prefill.actionId)
    : null;
  const boundary = prefill.boundaryId
    ? state.scene.boundaries.find((item) => item.id === prefill.boundaryId)
    : null;
  const startFrame =
    event?.startFrame ??
    prefill.startFrame ??
    (action ? Math.max(0, action.atFrame - 8) : boundary ? Math.max(0, boundary.atFrame - 18) : state.playheadFrame);
  const endFrame =
    event?.endFrame ??
    prefill.endFrame ??
    (action ? Math.min(state.scene.durationFrames, action.atFrame + 24) : boundary ? Math.min(state.scene.durationFrames, boundary.atFrame + 18) : Math.min(state.scene.durationFrames, startFrame + 24));
  const checkedActions = event?.actionIds ?? (action ? [action.id] : []);
  const checkedBoundaries =
    event?.boundaryIds ?? (boundary ? [boundary.id] : []);

  openModal({
    kicker: editing ? "EDIT SOUND EVENT" : "NEW SOUND EVENT",
    title: editing ? "编辑声音事件" : "新建声音事件",
    body: `
      <form id="modal-form" autocomplete="off">
        <div class="form-grid">
          <label class="form-field is-full">
            <span>事件名称</span>
            <input name="label" required maxlength="40" value="${escapeHtml(event?.label || "")}" placeholder="例：鞋跟踏入积水">
          </label>
          <label class="form-field">
            <span>声音类型</span>
            <select name="category">${categoryOptions(event?.category || "footstep")}</select>
          </label>
          <label class="form-field">
            <span>轨道层</span>
            <select name="layer">
              ${["FOLEY", "BG", "HARD", "DESIGN"]
                .map((layer) => `<option${layer === (event?.layer || "FOLEY") ? " selected" : ""}>${layer}</option>`)
                .join("")}
            </select>
          </label>
          <label class="form-field">
            <span>开始帧</span>
            <span class="frame-input">
              <input name="startFrame" type="number" min="0" max="${state.scene.durationFrames}" value="${startFrame}">
              <output data-tc-for="startFrame"></output>
            </span>
          </label>
          <label class="form-field">
            <span>结束帧</span>
            <span class="frame-input">
              <input name="endFrame" type="number" min="1" max="${state.scene.durationFrames}" value="${endFrame}">
              <output data-tc-for="endFrame"></output>
            </span>
          </label>
          <label class="form-field is-full">
            <span>增益</span>
            <span class="gain-row">
              <input name="gainDb" type="range" min="-30" max="6" step="1" value="${event?.gainDb ?? -6}">
              <output data-gain-for="gainDb">${event?.gainDb ?? -6} dB</output>
            </span>
          </label>
          <div class="form-field is-full">
            <span>关联画面动作 <small>可多选</small></span>
            <div class="check-grid">${actionCheckboxes(checkedActions)}</div>
          </div>
          <div class="form-field is-full">
            <span>关联片段边界 <small>跨切点持续时勾选</small></span>
            <div class="check-grid">${boundaryCheckboxes(checkedBoundaries)}</div>
          </div>
          <label class="form-field is-full">
            <span>拟音备注</span>
            <textarea name="notes" maxlength="240" placeholder="表演、材质、延续方式…">${escapeHtml(event?.notes || "")}</textarea>
          </label>
        </div>
      </form>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-primary" type="submit" form="modal-form">${editing ? "保存更改" : "创建事件"}</button>`,
    onReady: () => {
      bindFramePreview();
      const form = $("#modal-form");
      const gain = form.elements.namedItem("gainDb");
      gain.addEventListener("input", () => {
        form.querySelector("[data-gain-for]").textContent = `${gain.value} dB`;
      });
      form.addEventListener("submit", (submitEvent) => {
        submitEvent.preventDefault();
        const data = new FormData(form);
        const label = String(data.get("label") || "").trim();
        const start = Number(data.get("startFrame"));
        const end = Number(data.get("endFrame"));
        if (!label) {
          showToast("请填写事件名称", "error");
          return;
        }
        if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) {
          showToast("结束帧必须晚于开始帧", "error");
          return;
        }
        const safeStart = clamp(Math.round(start), 0, state.scene.durationFrames);
        const safeEnd = clamp(Math.round(end), 0, state.scene.durationFrames);
        if (safeEnd <= safeStart) {
          showToast("声音区间超出序列范围", "error");
          return;
        }
        const payload = {
          label,
          category: String(data.get("category")),
          startFrame: safeStart,
          endFrame: safeEnd,
          actionIds: data.getAll("actionIds").map(String),
          boundaryIds: data.getAll("boundaryIds").map(String),
          layer: String(data.get("layer")),
          gainDb: Number(data.get("gainDb")),
          notes: String(data.get("notes") || "").trim(),
        };
        if (editing) {
          Object.assign(event, payload);
        } else {
          const created = {
            id: makeId("e", state.scene.events),
            ...payload,
          };
          state.scene.events.push(created);
          state.selected = { type: "event", id: created.id };
          state.activeTab = "detail";
        }
        closeModal();
        commitMutation(editing ? "声音事件已更新" : "声音事件已创建");
        renderTimeline();
        renderTable();
        renderInspector();
      });
    },
  });
}

function openActionModal({ action = null, prefill = {} } = {}) {
  const editing = Boolean(action);
  const atFrame = action?.atFrame ?? prefill.atFrame ?? state.playheadFrame;
  const defaultClip = clipForFrame(state.scene, atFrame);
  const clipId = action?.clipId ?? prefill.clipId ?? defaultClip?.id;
  openModal({
    kicker: editing ? "EDIT PICTURE ACTION" : "NEW PICTURE ACTION",
    title: editing ? "编辑画面动作" : "新建画面动作",
    body: `
      <form id="modal-form" autocomplete="off">
        <div class="form-grid">
          <label class="form-field is-full">
            <span>动作名称</span>
            <input name="label" required maxlength="40" value="${escapeHtml(action?.label || "")}" placeholder="例：手撑湿墙减速">
          </label>
          <label class="form-field">
            <span>动作类型</span>
            <select name="kind">${categoryOptions(action?.kind || "footstep")}</select>
          </label>
          <label class="form-field">
            <span>角色</span>
            <input name="character" maxlength="30" value="${escapeHtml(action?.character || "林岚")}">
          </label>
          <label class="form-field">
            <span>所属片段</span>
            <select name="clipId">
              ${state.scene.clips
                .map(
                  (clip) =>
                    `<option value="${escapeHtml(clip.id)}"${clip.id === clipId ? " selected" : ""}>${escapeHtml(clip.shot)} · ${escapeHtml(clip.label)}</option>`,
                )
                .join("")}
            </select>
          </label>
          <label class="form-field">
            <span>动作帧</span>
            <span class="frame-input">
              <input name="atFrame" type="number" min="0" max="${state.scene.durationFrames}" value="${atFrame}">
              <output data-tc-for="atFrame"></output>
            </span>
          </label>
          <div class="form-field is-full">
            <span>相邻片段边界 <small>可多选</small></span>
            <div class="check-grid">${boundaryCheckboxes(action?.boundaryIds || [])}</div>
          </div>
        </div>
      </form>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-primary" type="submit" form="modal-form">${editing ? "保存更改" : "创建动作"}</button>`,
    onReady: () => {
      const form = $("#modal-form");
      const frameInput = form.elements.namedItem("atFrame");
      const output = form.querySelector('[data-tc-for="atFrame"]');
      const updateFrame = () => {
        output.textContent = framesToTimecode(Number(frameInput.value) || 0, state.scene.fps);
      };
      frameInput.addEventListener("input", updateFrame);
      updateFrame();
      form.addEventListener("submit", (submitEvent) => {
        submitEvent.preventDefault();
        const data = new FormData(form);
        const label = String(data.get("label") || "").trim();
        const frame = Number(data.get("atFrame"));
        if (!label) {
          showToast("请填写动作名称", "error");
          return;
        }
        if (!Number.isFinite(frame) || frame < 0 || frame > state.scene.durationFrames) {
          showToast("动作帧超出序列范围", "error");
          return;
        }
        const selectedClip = state.scene.clips.find(
          (clip) => clip.id === String(data.get("clipId")),
        );
        if (
          !selectedClip ||
          frame < selectedClip.startFrame ||
          frame >= selectedClip.endFrame
        ) {
          showToast("动作帧不在所选片段范围内", "error");
          return;
        }
        const payload = {
          label,
          kind: String(data.get("kind")),
          character: String(data.get("character") || "").trim(),
          clipId: String(data.get("clipId")),
          atFrame: Math.round(frame),
          boundaryIds: data.getAll("boundaryIds").map(String),
        };
        if (editing) {
          Object.assign(action, payload);
        } else {
          const created = {
            id: makeId("a", state.scene.actions),
            ...payload,
          };
          state.scene.actions.push(created);
          state.selected = { type: "action", id: created.id };
          state.activeTab = "detail";
        }
        closeModal();
        commitMutation(editing ? "画面动作已更新" : "画面动作已创建");
        renderTimeline();
        renderTable();
        renderInspector();
      });
    },
  });
}

function openEventLinksModal(eventId) {
  const event = state.scene.events.find((item) => item.id === eventId);
  if (!event) return;
  openModal({
    kicker: "RELATIONSHIP EDITOR",
    title: "编辑事件关系",
    body: `
      <form id="modal-form">
        <div class="detail-card" style="--entity-color:${categoryMeta(event.category).color};margin-bottom:16px">
          <div class="detail-top">
            <div>
              <span class="entity-type">SOUND EVENT · ${escapeHtml(event.id.toUpperCase())}</span>
              <h3>${escapeHtml(event.label)}</h3>
            </div>
            <span class="detail-id">${framesToTimecode(event.startFrame, state.scene.fps)}</span>
          </div>
        </div>
        <div class="form-grid">
          <div class="form-field is-full">
            <span>关联画面动作 <small>一个声音可服务多个动作</small></span>
            <div class="check-grid">${actionCheckboxes(event.actionIds)}</div>
          </div>
          <div class="form-field is-full">
            <span>关联片段边界 <small>跨切点时勾选</small></span>
            <div class="check-grid">${boundaryCheckboxes(event.boundaryIds)}</div>
          </div>
        </div>
      </form>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-primary" type="submit" form="modal-form">保存关系</button>`,
    onReady: () => {
      $("#modal-form").addEventListener("submit", (submitEvent) => {
        submitEvent.preventDefault();
        const data = new FormData(submitEvent.currentTarget);
        event.actionIds = data.getAll("actionIds").map(String);
        event.boundaryIds = data.getAll("boundaryIds").map(String);
        closeModal();
        commitMutation("事件关系已更新");
      });
    },
  });
}

function openActionLinksModal(actionId) {
  const action = state.scene.actions.find((item) => item.id === actionId);
  if (!action) return;
  openModal({
    kicker: "RELATIONSHIP EDITOR",
    title: "编辑动作邻接切点",
    body: `
      <form id="modal-form">
        <p class="matrix-intro">把动作标记在相邻切点上。动作与声音的绑定仍在“关系矩阵”中维护。</p>
        <div class="form-grid">
          <div class="form-field is-full">
            <span>相邻片段边界 <small>可多选</small></span>
            <div class="check-grid">${boundaryCheckboxes(action.boundaryIds)}</div>
          </div>
        </div>
      </form>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-primary" type="submit" form="modal-form">保存关系</button>`,
    onReady: () => {
      $("#modal-form").addEventListener("submit", (submitEvent) => {
        submitEvent.preventDefault();
        const data = new FormData(submitEvent.currentTarget);
        action.boundaryIds = data.getAll("boundaryIds").map(String);
        closeModal();
        commitMutation("动作邻接关系已更新");
      });
    },
  });
}

function openMergeModal(issue) {
  const peerId = issue.relatedIds.find((id) =>
    state.scene.events.some((event) => event.id === id),
  );
  const keep = state.scene.events.find((event) => event.id === issue.entityId);
  const peer = state.scene.events.find((event) => event.id === peerId);
  if (!keep || !peer) return;
  openModal({
    kicker: "DUPLICATE TRIGGER",
    title: "合并重复触发",
    body: `
      <div class="merge-compare">
        <div class="merge-card is-keep">
          <span>保留 · ${escapeHtml(keep.id.toUpperCase())}</span>
          <strong>${escapeHtml(keep.label)}</strong>
          <small>${framesToTimecode(keep.startFrame, state.scene.fps)} → ${framesToTimecode(keep.endFrame, state.scene.fps)}</small>
        </div>
        <div class="merge-arrow">←</div>
        <div class="merge-card">
          <span>移除 · ${escapeHtml(peer.id.toUpperCase())}</span>
          <strong>${escapeHtml(peer.label)}</strong>
          <small>${framesToTimecode(peer.startFrame, state.scene.fps)} → ${framesToTimecode(peer.endFrame, state.scene.fps)}</small>
        </div>
      </div>
      <p class="merge-note">合并后保留较早事件，并取两者区间的并集。所有动作与切点关系会去重后并入保留事件，避免同一动作再次触发同名声音。</p>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-danger" type="button" data-merge-confirm>确认合并</button>`,
    onReady: () => {
      $("[data-merge-confirm]").addEventListener("click", () => {
        keep.actionIds = [...new Set([...keep.actionIds, ...peer.actionIds])];
        keep.boundaryIds = [...new Set([...keep.boundaryIds, ...peer.boundaryIds])];
        keep.startFrame = Math.min(keep.startFrame, peer.startFrame);
        keep.endFrame = Math.max(keep.endFrame, peer.endFrame);
        keep.notes = [keep.notes, peer.notes]
          .filter(Boolean)
          .filter((note, index, notes) => notes.indexOf(note) === index)
          .join(" ");
        state.scene.events = state.scene.events.filter(
          (event) => event.id !== peer.id,
        );
        if (state.selected?.id === peer.id) {
          state.selected = { type: "event", id: keep.id };
        }
        closeModal();
        commitMutation("重复触发已合并");
      });
    },
  });
}

function openConfirmModal({ title, message, confirmLabel, onConfirm }) {
  openModal({
    kicker: "CONFIRM CHANGE",
    title,
    body: `<p class="merge-note" style="margin:0;font-size:10px">${escapeHtml(message)}</p>`,
    footer: `
      <button class="btn btn-quiet" type="button" data-modal-cancel>取消</button>
      <button class="btn btn-danger" type="button" data-confirm-action>${escapeHtml(confirmLabel)}</button>`,
    onReady: () => {
      $("[data-confirm-action]").addEventListener("click", onConfirm);
    },
  });
}

function downloadFile(filename, content, type) {
  const blob = new Blob([content], { type });
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.append(link);
  link.click();
  link.remove();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

function exportScene(kind) {
  const base = `${state.scene.episode || "scene"}-${state.scene.scene || "spotting"}-${state.scene.title || "foley"}`
    .replace(/[\\/:*?"<>|\s]+/g, "-")
    .replace(/-+/g, "-");
  if (kind === "csv") {
    downloadFile(
      `${base}-spotting.csv`,
      `\ufeff${spottingCsv(state.scene)}`,
      "text/csv;charset=utf-8",
    );
    showToast("Spotting CSV 已导出");
  } else {
    downloadFile(
      `${base}-replay.json`,
      replayJson(state.scene),
      "application/json",
    );
    showToast("可重放场景包已导出");
  }
  $("#export-menu").hidden = true;
}

async function importScene(file) {
  try {
    const text = await file.text();
    const imported = parseReplayJson(text);
    state.scene = imported;
    state.selected = null;
    state.activeTab = "review";
    state.matrixMode = 0;
    state.filter = "all";
    state.query = "";
    state.playheadFrame = 0;
    state.playing = false;
    $("#search-input").value = "";
    $$("#filter-chips button").forEach((button) => {
      button.classList.toggle("is-active", button.dataset.filter === "all");
    });
    $("#btn-play").classList.remove("is-playing");
    persistScene();
    renderAll();
    seekFrame(0);
    showToast("场景包已导入并可重放");
  } catch (error) {
    showToast(error.message || "导入失败", "error");
  } finally {
    $("#import-file").value = "";
  }
}

function frameFromClientX(clientX, element) {
  const rect = element.getBoundingClientRect();
  const ratio = clamp((clientX - rect.left) / rect.width, 0, 1);
  return Math.round(ratio * state.scene.durationFrames);
}

function handleTimelineClick(event) {
  const target = event.target.closest(
    "[data-event-id], [data-action-id], [data-boundary-id], [data-clip-id]",
  );
  if (target) {
    if (target.dataset.eventId) {
      selectEntity("event", target.dataset.eventId, { tab: "detail", seek: true });
    } else if (target.dataset.actionId) {
      selectEntity("action", target.dataset.actionId, {
        tab: "detail",
        seek: true,
      });
    } else if (target.dataset.boundaryId) {
      selectEntity("boundary", target.dataset.boundaryId, {
        tab: "detail",
        seek: true,
      });
    } else if (target.dataset.clipId) {
      const clip = state.scene.clips.find(
        (item) => item.id === target.dataset.clipId,
      );
      if (clip) {
        stopPlayback();
        seekFrame(clip.startFrame);
      }
    }
    return;
  }
  const track = event.target.closest(".lane-track, .timeline-ruler");
  if (track) {
    if (state.playing) stopPlayback();
    seekFrame(frameFromClientX(event.clientX, track));
  }
}

function handleDetailAction(action) {
  const selected = state.selected;
  if (!selected) return;
  if (action === "edit") {
    if (selected.type === "event") {
      openEventModal({
        event: state.scene.events.find((item) => item.id === selected.id),
      });
    } else if (selected.type === "action") {
      openActionModal({
        action: state.scene.actions.find((item) => item.id === selected.id),
      });
    }
  } else if (action === "delete") {
    if (selected.type === "event") deleteEvent(selected.id);
    if (selected.type === "action") deleteAction(selected.id);
  } else if (action === "audition") {
    const event = state.scene.events.find((item) => item.id === selected.id);
    if (event) {
      stopPlayback();
      seekFrame(event.startFrame);
      startPlayback();
    }
  } else if (action === "create-event") {
    openEventModal({ prefill: { actionId: selected.id } });
  } else if (action === "create-boundary-event") {
    openEventModal({ prefill: { boundaryId: selected.id } });
  } else if (action === "open-matrix") {
    state.activeTab = "matrix";
    state.matrixMode = 0;
    renderInspector();
  }
}

function handleFieldAction(action) {
  const selected = state.selected;
  if (!selected) return;
  if (action === "link-actions" || action === "link-boundaries") {
    openEventLinksModal(selected.id);
  } else if (action === "link-action-boundaries") {
    openActionLinksModal(selected.id);
  } else if (action === "create-event") {
    openEventModal({ prefill: { actionId: selected.id } });
  } else if (action === "create-boundary-event") {
    openEventModal({ prefill: { boundaryId: selected.id } });
  } else if (action === "open-matrix-boundary") {
    state.activeTab = "matrix";
    state.matrixMode = 1;
    renderInspector();
  } else if (action === "open-matrix") {
    state.activeTab = "matrix";
    state.matrixMode = 0;
    renderInspector();
  }
}

function handleDocumentClick(clickEvent) {
  const target = clickEvent.target;
  if (!(target instanceof Element)) return;

  if (target.id === "modal-backdrop") {
    closeModal();
    return;
  }
  if (target.closest("[data-modal-cancel]")) {
    closeModal();
    return;
  }
  if (target.closest("#btn-import")) {
    $("#import-file").click();
    return;
  }

  const exportToggle = target.closest("#btn-export");
  if (exportToggle) {
    $("#export-menu").hidden = !$("#export-menu").hidden;
    $("#new-menu").hidden = true;
    return;
  }
  const exportOption = target.closest("[data-export]");
  if (exportOption) {
    exportScene(exportOption.dataset.export);
    return;
  }
  const newToggle = target.closest("#btn-new");
  if (newToggle) {
    $("#new-menu").hidden = !$("#new-menu").hidden;
    $("#export-menu").hidden = true;
    return;
  }
  const newOption = target.closest("[data-new]");
  if (newOption) {
    $("#new-menu").hidden = true;
    if (newOption.dataset.new === "event") openEventModal();
    if (newOption.dataset.new === "action") openActionModal();
    return;
  }
  if (!target.closest(".menu-wrap")) {
    $("#export-menu").hidden = true;
    $("#new-menu").hidden = true;
  }

  const issueAction = target.closest("[data-issue-action]");
  if (issueAction) {
    clickEvent.stopPropagation();
    handleIssueAction(issueAction.dataset.issueId, issueAction.dataset.issueAction);
    return;
  }
  const issueCard = target.closest("[data-issue-id]");
  if (issueCard) {
    selectEntity(
      issueCard.dataset.entityType,
      issueCard.dataset.entityId,
      { tab: "detail", seek: true },
    );
    return;
  }

  const matrixMode = target.closest("[data-matrix-mode]");
  if (matrixMode) {
    state.matrixMode = Number(matrixMode.dataset.matrixMode);
    renderInspector();
    return;
  }
  const relationCheck = target.closest("[data-relation]");
  if (relationCheck) {
    toggleRelation(
      relationCheck.dataset.relation,
      relationCheck.dataset.rowId,
      relationCheck.dataset.columnId,
    );
    return;
  }

  const selectChip = target.closest("[data-select-type]");
  if (selectChip) {
    selectEntity(selectChip.dataset.selectType, selectChip.dataset.selectId, {
      tab: "detail",
      seek: true,
    });
    return;
  }
  const detailAction = target.closest("[data-detail-action]");
  if (detailAction) {
    handleDetailAction(detailAction.dataset.detailAction);
    return;
  }
  const fieldAction = target.closest("[data-field-action]");
  if (fieldAction) {
    handleFieldAction(fieldAction.dataset.fieldAction);
    return;
  }

  if (target.closest("#review-pill")) {
    state.activeTab = "review";
    $(".workspace").classList.remove("inspector-hidden");
    renderInspector();
    return;
  }
  const tab = target.closest("[data-tab]");
  if (tab) {
    state.activeTab = tab.dataset.tab;
    renderInspector();
    return;
  }
  if (target.closest("#btn-inspector-close")) {
    $(".workspace").classList.add("inspector-hidden");
    return;
  }

  const filter = target.closest("[data-filter]");
  if (filter) {
    state.filter = filter.dataset.filter;
    $$("#filter-chips button").forEach((button) => {
      button.classList.toggle("is-active", button === filter);
    });
    renderTable();
    return;
  }

  if (target.closest("#btn-start")) {
    stopPlayback();
    seekFrame(0);
    return;
  }
  if (target.closest("#btn-back")) {
    stopPlayback();
    seekFrame(state.playheadFrame - 1);
    return;
  }
  if (target.closest("#btn-forward")) {
    stopPlayback();
    seekFrame(state.playheadFrame + 1);
    return;
  }
  if (target.closest("#btn-play")) {
    togglePlayback();
    return;
  }
  if (target.closest("#btn-sound")) {
    state.muted = !state.muted;
    const button = $("#btn-sound");
    button.classList.toggle("is-muted", state.muted);
    button.setAttribute("aria-pressed", String(state.muted));
    button.setAttribute("aria-label", state.muted ? "取消静音" : "静音");
    if (state.muted) {
      stopPlayback();
    } else {
      ensureAudioContext();
    }
    return;
  }

  const tableRow = target.closest("tr[data-event-id]");
  if (tableRow) {
    selectEntity("event", tableRow.dataset.eventId, {
      tab: "detail",
      seek: true,
    });
    return;
  }

  if (target.closest("#timeline")) {
    handleTimelineClick(clickEvent);
  }
}

function handleKeydown(keyboardEvent) {
  if (keyboardEvent.key === "Escape") {
    if (!$("#modal-backdrop").hidden) {
      closeModal();
      return;
    }
    $("#export-menu").hidden = true;
    $("#new-menu").hidden = true;
    return;
  }
  const tag = keyboardEvent.target.tagName;
  if (
    ["INPUT", "TEXTAREA", "SELECT", "BUTTON"].includes(tag) ||
    !$("#modal-backdrop").hidden
  ) {
    return;
  }
  if (keyboardEvent.code === "Space") {
    keyboardEvent.preventDefault();
    togglePlayback();
  } else if (keyboardEvent.key === "ArrowLeft") {
    keyboardEvent.preventDefault();
    stopPlayback();
    seekFrame(state.playheadFrame - (keyboardEvent.shiftKey ? state.scene.fps : 1));
  } else if (keyboardEvent.key === "ArrowRight") {
    keyboardEvent.preventDefault();
    stopPlayback();
    seekFrame(state.playheadFrame + (keyboardEvent.shiftKey ? state.scene.fps : 1));
  } else if (keyboardEvent.key === "Home") {
    stopPlayback();
    seekFrame(0);
  } else if (keyboardEvent.key === "End") {
    stopPlayback();
    seekFrame(state.scene.durationFrames);
  }
}

function init() {
  document.addEventListener("click", handleDocumentClick);
  document.addEventListener("keydown", handleKeydown);
  $("#modal-close").addEventListener("click", closeModal);
  $("#import-file").addEventListener("change", (changeEvent) => {
    const [file] = changeEvent.target.files;
    if (file) importScene(file);
  });
  $("#search-input").addEventListener("input", (inputEvent) => {
    state.query = inputEvent.target.value;
    renderTable();
  });
  $("#spotting-body").addEventListener("keydown", (keyboardEvent) => {
    if (keyboardEvent.key !== "Enter") return;
    const row = keyboardEvent.target.closest("tr[data-event-id]");
    if (row) {
      selectEntity("event", row.dataset.eventId, {
        tab: "detail",
        seek: true,
      });
    }
  });
  window.addEventListener("resize", renderPlayhead);
  window.__CUTLINE__ = {
    getScene: () => JSON.parse(JSON.stringify(state.scene)),
    getIssues: () => JSON.parse(JSON.stringify(state.issues)),
    exportCsv: () => spottingCsv(state.scene),
    exportReplay: () => replayJson(state.scene),
  };
  renderAll();
  seekFrame(0);
}

init();
