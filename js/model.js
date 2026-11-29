export const SCENE_SCHEMA = "cutline.foley-spotting";
export const SCENE_VERSION = 1;

const pad = (value, length = 2) => String(value).padStart(length, "0");

export function framesToTimecode(frames, fps = 24) {
  const safeFrames = Math.max(0, Math.round(Number(frames) || 0));
  const totalSeconds = Math.floor(safeFrames / fps);
  const hours = Math.floor(totalSeconds / 3600);
  const minutes = Math.floor((totalSeconds % 3600) / 60);
  const seconds = totalSeconds % 60;
  const frame = safeFrames % fps;
  return `${pad(hours)}:${pad(minutes)}:${pad(seconds)}:${pad(frame)}`;
}

export function framesToSeconds(frames, fps = 24) {
  return Math.max(0, Number(frames) || 0) / fps;
}

export function formatSeconds(frames, fps = 24, digits = 2) {
  return `${framesToSeconds(frames, fps).toFixed(digits)}s`;
}

export function formatDuration(frames, fps = 24) {
  return framesToTimecode(frames, fps);
}

export function createSampleScene() {
  return {
    schema: SCENE_SCHEMA,
    version: SCENE_VERSION,
    id: "scene-s03",
    project: "雨夜追车",
    episode: "EP04",
    scene: "S03",
    title: "门廊对峙",
    fps: 24,
    durationFrames: 348,
    updatedAt: "2026-11-30T00:00:00.000Z",
    clips: [
      {
        id: "clip-01",
        shot: "S03-01",
        label: "雨幕 · 接近",
        startFrame: 0,
        endFrame: 116,
        source: "A003C012",
        unit: "MAIN",
      },
      {
        id: "clip-02",
        shot: "S03-02",
        label: "门廊 · 争执",
        startFrame: 116,
        endFrame: 230,
        source: "A004C007",
        unit: "MAIN",
      },
      {
        id: "clip-03",
        shot: "S03-03",
        label: "门内 · 喘息",
        startFrame: 230,
        endFrame: 348,
        source: "A006C019",
        unit: "MAIN",
      },
    ],
    boundaries: [
      {
        id: "b-01",
        name: "CUT 01",
        atFrame: 116,
        fromClipId: "clip-01",
        toClipId: "clip-02",
        note: "硬切 · 门轴声压过切点",
      },
      {
        id: "b-02",
        name: "CUT 02",
        atFrame: 230,
        fromClipId: "clip-02",
        toClipId: "clip-03",
        note: "动作切 · 呼吸不换气",
      },
    ],
    actions: [
      {
        id: "a-01",
        atFrame: 30,
        clipId: "clip-01",
        label: "鞋跟踏入积水",
        kind: "footstep",
        character: "林岚",
        boundaryIds: [],
      },
      {
        id: "a-02",
        atFrame: 148,
        clipId: "clip-02",
        label: "右手推开铁门",
        kind: "prop",
        character: "林岚",
        boundaryIds: ["b-01"],
      },
      {
        id: "a-03",
        atFrame: 181,
        clipId: "clip-02",
        label: "肩部撞上门板",
        kind: "impact",
        character: "林岚",
        boundaryIds: [],
      },
      {
        id: "a-04",
        atFrame: 290,
        clipId: "clip-03",
        label: "回身急促喘息",
        kind: "breath",
        character: "林岚",
        boundaryIds: ["b-02"],
      },
      {
        id: "a-05",
        atFrame: 227,
        clipId: "clip-02",
        label: "衣料擦过砖墙",
        kind: "cloth",
        character: "林岚",
        boundaryIds: ["b-02"],
      },
      {
        id: "a-06",
        atFrame: 55,
        clipId: "clip-01",
        label: "手撑湿墙减速",
        kind: "cloth",
        character: "林岚",
        boundaryIds: [],
      },
    ],
    events: [
      {
        id: "e-01",
        label: "湿鞋脚步",
        category: "footstep",
        startFrame: 20,
        endFrame: 96,
        actionIds: ["a-01"],
        boundaryIds: [],
        layer: "FOLEY",
        gainDb: -3,
        notes: "双足交替，右足重音；保持鞋底水声。",
      },
      {
        id: "e-02",
        label: "铁门轴低鸣",
        category: "prop",
        startFrame: 94,
        endFrame: 134,
        actionIds: ["a-02"],
        boundaryIds: ["b-01"],
        layer: "FOLEY",
        gainDb: -6,
        notes: "从镜头 01 尾延续到 02，切点不换气。",
      },
      {
        id: "e-03",
        label: "铁门撞击",
        category: "impact",
        startFrame: 178,
        endFrame: 194,
        actionIds: ["a-03"],
        boundaryIds: [],
        layer: "FOLEY",
        gainDb: -1,
        notes: "肩撞点，加一记金属余振。",
      },
      {
        id: "e-04",
        label: "雨声底噪",
        category: "ambience",
        startFrame: 0,
        endFrame: 348,
        actionIds: ["a-01", "a-02", "a-03", "a-04"],
        boundaryIds: ["b-01", "b-02"],
        layer: "BG",
        gainDb: -18,
        notes: "整场连续铺底，两个切点均不重新触发。",
      },
      {
        id: "e-05",
        label: "急促呼吸",
        category: "breath",
        startFrame: 205,
        endFrame: 318,
        actionIds: ["a-04"],
        boundaryIds: ["b-02"],
        layer: "FOLEY",
        gainDb: -4,
        notes: "跨 CUT 02 延续，气口落在镜头 03。",
      },
      {
        id: "e-06",
        label: "湿鞋脚步",
        category: "footstep",
        startFrame: 46,
        endFrame: 61,
        actionIds: ["a-01"],
        boundaryIds: [],
        layer: "FOLEY",
        gainDb: -8,
        notes: "疑似补录重复触发，等待合并。",
      },
      {
        id: "e-07",
        label: "掌心擦墙",
        category: "cloth",
        startFrame: 55,
        endFrame: 76,
        actionIds: ["a-06"],
        boundaryIds: [],
        layer: "FOLEY",
        gainDb: -7,
        notes: "掌根擦过湿砖，短促毛刺感。",
      },
      {
        id: "e-08",
        label: "远处闷雷",
        category: "ambience",
        startFrame: 168,
        endFrame: 220,
        actionIds: [],
        boundaryIds: [],
        layer: "BG",
        gainDb: -20,
        notes: "留作氛围备选，尚未绑定画面动作。",
      },
    ],
  };
}

export function categoryMeta(category) {
  const entries = {
    footstep: { label: "脚步", color: "#e5b567" },
    prop: { label: "道具", color: "#f0815b" },
    impact: { label: "撞击", color: "#ef6262" },
    breath: { label: "呼吸", color: "#87c7be" },
    cloth: { label: "衣料", color: "#b5a2dd" },
    ambience: { label: "氛围", color: "#6699b3" },
  };
  return entries[category] || { label: category || "未分类", color: "#9aa3ad" };
}

export function clipForFrame(scene, frame) {
  return scene.clips.find(
    (clip) => frame >= clip.startFrame && frame < clip.endFrame,
  ) || scene.clips[scene.clips.length - 1];
}

export function boundaryAtFrame(scene, frame) {
  return scene.boundaries.find((boundary) => boundary.atFrame === frame);
}

export function eventCrossesBoundary(event, boundary) {
  return event.startFrame < boundary.atFrame && event.endFrame > boundary.atFrame;
}

export function eventClips(scene, event) {
  return scene.clips.filter(
    (clip) =>
      event.startFrame < clip.endFrame && event.endFrame > clip.startFrame,
  );
}

export function eventSegments(scene, event) {
  return eventClips(scene, event).map((clip) => {
    const startFrame = Math.max(event.startFrame, clip.startFrame);
    const endFrame = Math.min(event.endFrame, clip.endFrame);
    const crossed = scene.boundaries.filter(
      (boundary) =>
        eventCrossesBoundary(event, boundary) &&
        boundary.atFrame >= startFrame &&
        boundary.atFrame <= endFrame,
    );
    return {
      clip,
      startFrame,
      endFrame,
      clipInFrame: startFrame - clip.startFrame,
      clipOutFrame: endFrame - clip.startFrame,
      durationFrames: Math.max(0, endFrame - startFrame),
      crossedBoundaries: crossed,
    };
  });
}

export function actionEvents(scene, actionId) {
  return scene.events.filter((event) => event.actionIds.includes(actionId));
}

export function boundaryEvents(scene, boundaryId) {
  return scene.events.filter(
    (event) =>
      event.boundaryIds.includes(boundaryId) ||
      eventCrossesBoundary(
        event,
        scene.boundaries.find((boundary) => boundary.id === boundaryId),
      ),
  );
}

export function boundaryActions(scene, boundaryId) {
  return scene.actions.filter((action) =>
    action.boundaryIds.includes(boundaryId),
  );
}

export function sceneStats(scene) {
  const crossings = scene.events.filter((event) =>
    scene.boundaries.some((boundary) => eventCrossesBoundary(event, boundary)),
  );
  return {
    clipCount: scene.clips.length,
    boundaryCount: scene.boundaries.length,
    actionCount: scene.actions.length,
    eventCount: scene.events.length,
    relationCount:
      scene.events.reduce(
        (sum, event) =>
          sum + event.actionIds.length + event.boundaryIds.length,
        0,
      ) +
      scene.actions.reduce(
        (sum, action) => sum + action.boundaryIds.length,
        0,
      ),
    crossingCount: crossings.length,
  };
}

function normaliseCueName(value) {
  return String(value || "")
    .trim()
    .toLocaleLowerCase()
    .replace(/[\s·_\-]+/g, "");
}

function rangesOverlap(first, second) {
  return first.startFrame < second.endFrame && first.endFrame > second.startFrame;
}

export function detectIssues(scene) {
  const issues = [];
  const actionsById = new Map(scene.actions.map((action) => [action.id, action]));
  const boundariesById = new Map(
    scene.boundaries.map((boundary) => [boundary.id, boundary]),
  );
  const clipsById = new Map(scene.clips.map((clip) => [clip.id, clip]));

  scene.actions.forEach((action) => {
    if (actionEvents(scene, action.id).length === 0) {
      issues.push({
        id: `orphan-action-${action.id}`,
        type: "orphan-action",
        severity: "warning",
        label: "孤立画面动作",
        message: `“${action.label}”尚未绑定任何声音事件。`,
        entityType: "action",
        entityId: action.id,
        relatedIds: [],
      });
    }
  });

  scene.events.forEach((event) => {
    if (event.actionIds.length === 0) {
      issues.push({
        id: `orphan-event-${event.id}`,
        type: "orphan-event",
        severity: "warning",
        label: "孤立声音事件",
        message: `“${event.label}”没有对应的画面动作。`,
        entityType: "event",
        entityId: event.id,
        relatedIds: [],
      });
    }
  });

  scene.boundaries.forEach((boundary) => {
    if (
      boundaryEvents(scene, boundary.id).length === 0 &&
      boundaryActions(scene, boundary.id).length === 0
    ) {
      issues.push({
        id: `orphan-boundary-${boundary.id}`,
        type: "orphan-boundary",
        severity: "warning",
        label: "孤立片段边界",
        message: `${boundary.name} 没有跨切点声音或关联动作。`,
        entityType: "boundary",
        entityId: boundary.id,
        relatedIds: [],
      });
    }
  });

  scene.events.forEach((event) => {
    event.actionIds.forEach((actionId) => {
      if (!actionsById.has(actionId)) {
        issues.push({
          id: `dangling-action-${event.id}-${actionId}`,
          type: "dangling-link",
          severity: "error",
          label: "关系指向缺失动作",
          message: `“${event.label}”关联了不存在的动作 ${actionId}。`,
          entityType: "event",
          entityId: event.id,
          relatedIds: [actionId],
        });
      }
    });
  });

  for (let firstIndex = 0; firstIndex < scene.events.length; firstIndex += 1) {
    const first = scene.events[firstIndex];
    for (
      let secondIndex = firstIndex + 1;
      secondIndex < scene.events.length;
      secondIndex += 1
    ) {
      const second = scene.events[secondIndex];
      if (
        normaliseCueName(first.label) !== normaliseCueName(second.label) ||
        first.category !== second.category ||
        !rangesOverlap(first, second)
      ) {
        continue;
      }
      const sharedActionIds = first.actionIds.filter(
        (id) => second.actionIds.includes(id) && actionsById.has(id),
      );
      const startsClose =
        Math.abs(first.startFrame - second.startFrame) <= 2;
      if (sharedActionIds.length === 0 && !startsClose) continue;
      const sharedNames = sharedActionIds
        .map((id) => actionsById.get(id)?.label)
        .filter(Boolean);
      issues.push({
        id: `duplicate-${first.id}-${second.id}`,
        type: "duplicate-trigger",
        severity: "error",
        label: "重复触发",
        message: sharedNames.length
          ? `“${first.label}”与“${second.label}”同名同类、时间重叠，并同时绑定“${sharedNames.join(" / ")}”。`
          : `“${first.label}”与“${second.label}”同名同类，起播点仅相差 ${Math.abs(first.startFrame - second.startFrame)} 帧且区间重叠。`,
        entityType: "event",
        entityId: first.id,
        relatedIds: [second.id, ...sharedActionIds],
      });
    }
  }

  scene.events.forEach((event) => {
    event.boundaryIds.forEach((boundaryId) => {
      const boundary = boundariesById.get(boundaryId);
      if (!boundary) {
        issues.push({
          id: `dangling-boundary-${event.id}-${boundaryId}`,
          type: "dangling-link",
          severity: "error",
          label: "关系指向缺失切点",
          message: `“${event.label}”关联了不存在的切点 ${boundaryId}。`,
          entityType: "event",
          entityId: event.id,
          relatedIds: [boundaryId],
        });
      } else if (!eventCrossesBoundary(event, boundary)) {
        issues.push({
          id: `boundary-mismatch-${event.id}-${boundaryId}`,
          type: "boundary-mismatch",
          severity: "info",
          label: "切点关系未跨切",
          message: `“${event.label}”关联了 ${boundary.name}，但声音区间没有越过该切点。`,
          entityType: "event",
          entityId: event.id,
          relatedIds: [boundaryId],
        });
      }
    });
  });

  scene.actions.forEach((action) => {
    action.boundaryIds.forEach((boundaryId) => {
      if (!boundariesById.has(boundaryId)) {
        issues.push({
          id: `dangling-action-boundary-${action.id}-${boundaryId}`,
          type: "dangling-link",
          severity: "error",
          label: "动作关系指向缺失切点",
          message: `“${action.label}”关联了不存在的切点 ${boundaryId}。`,
          entityType: "action",
          entityId: action.id,
          relatedIds: [boundaryId],
        });
      }
    });
    if (!clipsById.has(action.clipId)) {
      issues.push({
        id: `dangling-action-clip-${action.id}`,
        type: "dangling-link",
        severity: "error",
        label: "动作指向缺失片段",
        message: `“${action.label}”所属片段 ${action.clipId} 不存在。`,
        entityType: "action",
        entityId: action.id,
        relatedIds: [action.clipId],
      });
    }
  });

  scene.events.forEach((event) => {
    if (event.endFrame <= event.startFrame) {
      issues.push({
        id: `invalid-range-${event.id}`,
        type: "invalid-range",
        severity: "error",
        label: "无效声音区间",
        message: `“${event.label}”的结束时间必须晚于开始时间。`,
        entityType: "event",
        entityId: event.id,
        relatedIds: [],
      });
    }
    if (event.actionIds.length > 0) {
      const actualCrossings = scene.boundaries.filter((boundary) =>
        eventCrossesBoundary(event, boundary),
      );
      actualCrossings.forEach((boundary) => {
        if (!event.boundaryIds.includes(boundary.id)) {
          issues.push({
            id: `undeclared-crossing-${event.id}-${boundary.id}`,
            type: "undeclared-crossing",
            severity: "info",
            label: "跨切点未登记",
            message: `“${event.label}”越过 ${boundary.name}，但未显式关联该切点。`,
            entityType: "event",
            entityId: event.id,
            relatedIds: [boundary.id],
          });
        }
      });
    }
  });

  return issues;
}

export function issueSummary(issues) {
  return {
    total: issues.length,
    errors: issues.filter((issue) => issue.severity === "error").length,
    warnings: issues.filter((issue) => issue.severity === "warning").length,
    infos: issues.filter((issue) => issue.severity === "info").length,
  };
}

export function spottingRows(scene) {
  const actionsById = new Map(scene.actions.map((action) => [action.id, action]));
  const issues = detectIssues(scene);
  const reviewByEvent = new Map();
  issues.forEach((issue) => {
    const eventIds = [];
    if (issue.entityType === "event") eventIds.push(issue.entityId);
    if (issue.type === "duplicate-trigger") {
      eventIds.push(
        ...issue.relatedIds.filter((id) => scene.events.some((event) => event.id === id)),
      );
    }
    eventIds.forEach((eventId) => {
      const flags = reviewByEvent.get(eventId) || new Set();
      flags.add(issue.type);
      reviewByEvent.set(eventId, flags);
    });
  });
  return scene.events.flatMap((event) =>
    eventSegments(scene, event).map((segment, index) => {
      const actionNames = event.actionIds
        .map((actionId) => actionsById.get(actionId)?.label)
        .filter(Boolean);
      const reviewFlags = [...(reviewByEvent.get(event.id) || [])];
      return {
        cueId: `${event.id.toUpperCase()}-${pad(index + 1)}`,
        eventId: event.id,
        sceneId: scene.id,
        fps: scene.fps,
        event: event.label,
        category: categoryMeta(event.category).label,
        categoryKey: event.category,
        clipId: segment.clip.id,
        shot: segment.clip.shot,
        sequenceInFrame: segment.startFrame,
        sequenceOutFrame: segment.endFrame,
        sequenceInTc: framesToTimecode(segment.startFrame, scene.fps),
        sequenceOutTc: framesToTimecode(segment.endFrame, scene.fps),
        clipInFrame: segment.clipInFrame,
        clipOutFrame: segment.clipOutFrame,
        clipInTc: framesToTimecode(segment.clipInFrame, scene.fps),
        clipOutTc: framesToTimecode(segment.clipOutFrame, scene.fps),
        durationFrames: segment.durationFrames,
        durationTc: framesToTimecode(segment.durationFrames, scene.fps),
        actionIds: event.actionIds.join(","),
        actionNames: actionNames.join(" / "),
        boundaryIds: event.boundaryIds.join(","),
        crossedBoundaryIds: segment.crossedBoundaries
          .map((boundary) => boundary.id)
          .join(","),
        layer: event.layer,
        gainDb: event.gainDb,
        notes: event.notes,
        reviewFlags: [...new Set(reviewFlags)].join(","),
      };
    }),
  );
}

function escapeCsv(value) {
  const text = String(value ?? "");
  return /[",\n\r]/.test(text) ? `"${text.replace(/"/g, '""')}"` : text;
}

export function spottingCsv(scene) {
  const columns = [
    ["cue_id", "cueId"],
    ["event_id", "eventId"],
    ["scene_id", "sceneId"],
    ["fps", "fps"],
    ["event", "event"],
    ["category", "category"],
    ["clip_id", "clipId"],
    ["shot", "shot"],
    ["sequence_in", "sequenceInTc"],
    ["sequence_out", "sequenceOutTc"],
    ["sequence_in_frame", "sequenceInFrame"],
    ["sequence_out_frame", "sequenceOutFrame"],
    ["clip_in", "clipInTc"],
    ["clip_out", "clipOutTc"],
    ["clip_in_frame", "clipInFrame"],
    ["clip_out_frame", "clipOutFrame"],
    ["duration", "durationTc"],
    ["duration_frames", "durationFrames"],
    ["action_ids", "actionIds"],
    ["action_names", "actionNames"],
    ["boundary_ids", "boundaryIds"],
    ["crossed_boundaries", "crossedBoundaryIds"],
    ["layer", "layer"],
    ["gain_db", "gainDb"],
    ["notes", "notes"],
    ["review_flags", "reviewFlags"],
  ];
  const rows = spottingRows(scene);
  return [
    columns.map(([header]) => header).join(","),
    ...rows.map((row) =>
      columns.map(([, key]) => escapeCsv(row[key])).join(","),
    ),
  ].join("\r\n");
}

function checksum(text) {
  let hash = 2166136261;
  for (let index = 0; index < text.length; index += 1) {
    hash ^= text.charCodeAt(index);
    hash = Math.imul(hash, 16777619);
  }
  return (hash >>> 0).toString(16).padStart(8, "0");
}

export function replayDocument(scene) {
  const issues = detectIssues(scene);
  const replay = {
    format: SCENE_SCHEMA,
    version: SCENE_VERSION,
    exportedAt: new Date().toISOString(),
    fps: scene.fps,
    durationFrames: scene.durationFrames,
    scene: {
      id: scene.id,
      project: scene.project,
      episode: scene.episode,
      scene: scene.scene,
      title: scene.title,
    },
    clips: scene.clips,
    boundaries: scene.boundaries,
    actions: scene.actions,
    events: scene.events,
    spotting: spottingRows(scene),
    review: issueSummary(issues),
    issues,
  };
  replay.integrity = checksum(JSON.stringify({ ...replay, integrity: "" }));
  return replay;
}

export function replayJson(scene) {
  return JSON.stringify(replayDocument(scene), null, 2);
}

export function validateScene(scene) {
  const errors = [];
  if (!scene || typeof scene !== "object") {
    return { valid: false, errors: ["文件内容不是对象。"] };
  }
  ["id", "project", "scene"].forEach((key) => {
    if (!scene[key]) errors.push(`缺少场景字段 ${key}。`);
  });
  if (!Number.isFinite(Number(scene.fps)) || Number(scene.fps) <= 0) {
    errors.push("fps 必须是正数。");
  }
  if (!Array.isArray(scene.clips) || scene.clips.length === 0) {
    errors.push("至少需要一个片段。");
  }
  ["boundaries", "actions", "events"].forEach((key) => {
    if (!Array.isArray(scene[key])) errors.push(`${key} 必须是数组。`);
  });
  if (errors.length > 0) return { valid: false, errors };

  const clipIds = new Set(scene.clips.map((clip) => clip.id));
  const boundaryIds = new Set(scene.boundaries.map((boundary) => boundary.id));
  scene.boundaries.forEach((boundary) => {
    if (!clipIds.has(boundary.fromClipId) || !clipIds.has(boundary.toClipId)) {
      errors.push(`${boundary.name || boundary.id} 的片段引用无效。`);
    }
    if (!Number.isFinite(Number(boundary.atFrame))) {
      errors.push(`${boundary.name || boundary.id} 缺少 atFrame。`);
    }
  });
  scene.actions.forEach((action) => {
    if (!clipIds.has(action.clipId)) {
      errors.push(`${action.label || action.id} 的片段引用无效。`);
    }
    if (!Array.isArray(action.boundaryIds)) {
      errors.push(`${action.label || action.id} 的 boundaryIds 必须是数组。`);
    }
  });
  scene.events.forEach((event) => {
    if (!Array.isArray(event.actionIds) || !Array.isArray(event.boundaryIds)) {
      errors.push(`${event.label || event.id} 的关系字段必须是数组。`);
    }
    if (!Number.isFinite(Number(event.startFrame))) {
      errors.push(`${event.label || event.id} 缺少 startFrame。`);
    }
    if (!Number.isFinite(Number(event.endFrame))) {
      errors.push(`${event.label || event.id} 缺少 endFrame。`);
    }
    (event.boundaryIds || []).forEach((id) => {
      if (!boundaryIds.has(id)) {
        errors.push(`${event.label || event.id} 引用了未知切点 ${id}。`);
      }
    });
  });
  return { valid: errors.length === 0, errors };
}

export function sceneFromReplayDocument(document) {
  if (!document || typeof document !== "object") {
    throw new Error("文件内容不是对象。");
  }
  if (document.format && document.format !== SCENE_SCHEMA) {
    throw new Error(`不支持的文件格式：${document.format}`);
  }
  const scene = document.scene && document.clips
    ? {
        schema: SCENE_SCHEMA,
        version: SCENE_VERSION,
        ...document.scene,
        fps: Number(document.fps || document.scene.fps || 24),
        durationFrames: Number(
          document.durationFrames ||
            document.scene.durationFrames ||
            document.clips[document.clips.length - 1]?.endFrame ||
            0,
        ),
        clips: document.clips,
        boundaries: document.boundaries || [],
        actions: document.actions || [],
        events: document.events || [],
      }
    : document;
  const validation = validateScene(scene);
  if (!validation.valid) {
    throw new Error(validation.errors.join("\n"));
  }
  return {
    ...scene,
    fps: Number(scene.fps),
    durationFrames: Number(scene.durationFrames),
    updatedAt: new Date().toISOString(),
  };
}

export function parseReplayJson(text) {
  let parsed;
  try {
    parsed = JSON.parse(text);
  } catch {
    throw new Error("JSON 解析失败，请检查文件是否完整。");
  }
  return sceneFromReplayDocument(parsed);
}

export function makeId(prefix, collection) {
  const used = new Set(collection.map((item) => item.id));
  let index = collection.length + 1;
  let id = `${prefix}-${pad(index)}`;
  while (used.has(id)) {
    index += 1;
    id = `${prefix}-${pad(index)}`;
  }
  return id;
}

export function eventLabelForCategory(category) {
  return categoryMeta(category).label;
}
