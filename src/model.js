export const INITIAL_STATE = {
  ports: [
    { id: "P01", connector: "HDMI 1", name: "主机位", kind: "camera", online: true },
    { id: "P02", connector: "HDMI 2", name: "游机位", kind: "camera", online: true },
    { id: "P03", connector: "SDI 3", name: "侧机位", kind: "camera", online: true },
    { id: "P04", connector: "INT 4", name: "内部彩条", kind: "generator", online: true },
    { id: "P05", connector: "SDI 5", name: "录像回放", kind: "player", online: true },
    { id: "P06", connector: "NDI 6", name: "场外连线", kind: "remote", online: false },
    { id: "P07", connector: "IP 7", name: "远端返送", kind: "remote", online: false },
    { id: "P08", connector: "SDI 8", name: "演播室返送", kind: "return", online: true }
  ],
  sources: [
    {
      id: "SRC-CAM1",
      portId: "P01",
      label: "主机位",
      shortLabel: "CAM 1",
      tone: "mint"
    },
    {
      id: "SRC-CAM2",
      portId: "P02",
      label: "游机位",
      shortLabel: "CAM 2",
      tone: "blue"
    },
    {
      id: "SRC-CAM3",
      portId: "P03",
      label: "侧机位",
      shortLabel: "CAM 3",
      tone: "violet"
    },
    {
      id: "SRC-BARS",
      portId: "P04",
      label: "标准彩条",
      shortLabel: "BARS",
      tone: "amber"
    },
    {
      id: "SRC-VTR",
      portId: "P05",
      label: "录像回放",
      shortLabel: "VTR",
      tone: "rose"
    },
    {
      id: "SRC-FEED",
      portId: "P06",
      label: "场外连线",
      shortLabel: "FEED",
      tone: "cyan"
    },
    {
      id: "SRC-RETURN",
      portId: "P07",
      label: "远端返送",
      shortLabel: "RETURN",
      tone: "slate"
    },
    {
      id: "SRC-STUDIO",
      portId: "P08",
      label: "演播室返送",
      shortLabel: "STUDIO",
      tone: "green"
    }
  ],
  backups: {
    "SRC-CAM1": "SRC-CAM2",
    "SRC-CAM2": "SRC-CAM1",
    "SRC-FEED": "SRC-VTR"
  },
  destinations: [
    { id: "PGM", label: "节目输出", hint: "PROGRAM" },
    { id: "AUX1", label: "大屏输出", hint: "AUX 1" },
    { id: "AUX2", label: "录机输出", hint: "AUX 2" },
    { id: "CLN", label: "洁净输出", hint: "CLEAN" }
  ],
  crosspoints: {
    PGM: { sourceId: "SRC-CAM1", barsHold: true },
    AUX1: { sourceId: "SRC-BARS", barsHold: false },
    AUX2: { sourceId: "SRC-FEED", barsHold: false },
    CLN: { sourceId: "SRC-RETURN", barsHold: false }
  }
};

function indexById(items) {
  return new Map(items.map((item) => [item.id, item]));
}

export function getIndexes(state) {
  return {
    ports: indexById(state.ports),
    sources: indexById(state.sources),
    destinations: indexById(state.destinations)
  };
}

export function detectBackupLoops(backups) {
  const loops = [];
  const signatures = new Set();

  for (const start of Object.keys(backups)) {
    const path = [];
    const positions = new Map();
    let current = start;

    while (current && backups[current] && !positions.has(current)) {
      positions.set(current, path.length);
      path.push(current);
      current = backups[current];
    }

    if (!current || !positions.has(current)) continue;

    const cycle = path.slice(positions.get(current));
    const minimum = cycle.reduce(
      (best, id, index) => (id < cycle[best] ? index : best),
      0
    );
    const canonical = [...cycle.slice(minimum), ...cycle.slice(0, minimum)];
    const signature = canonical.join(">");

    if (!signatures.has(signature)) {
      signatures.add(signature);
      loops.push(canonical);
    }
  }

  return loops;
}

export function resolveSource(state, sourceId) {
  const { ports, sources } = getIndexes(state);
  const chain = [];
  const visited = new Set();
  let currentId = sourceId;

  if (!currentId) {
    return { source: null, port: null, chain, status: "no-source", issue: null };
  }

  while (currentId) {
    if (visited.has(currentId)) {
      return {
        source: null,
        port: null,
        chain,
        status: "loop",
        issue: "backup-loop"
      };
    }

    const source = sources.get(currentId);
    if (!source) {
      return {
        source: null,
        port: null,
        chain,
        status: "no-source",
        issue: "missing-source"
      };
    }

    visited.add(currentId);
    const port = ports.get(source.portId) ?? null;
    chain.push({ source, port, via: chain.length === 0 ? "primary" : "backup" });

    if (port?.online) {
      return {
        source,
        port,
        chain,
        status: chain.length === 1 ? "primary" : "backup",
        issue: null
      };
    }

    currentId = state.backups[currentId] ?? null;
  }

  return {
    source: null,
    port: null,
    chain,
    status: "no-source",
    issue: "no-viable-backup"
  };
}

export function resolveDestination(state, destinationId, override = {}) {
  const { sources } = getIndexes(state);
  const crosspoint = state.crosspoints[destinationId] ?? {
    sourceId: null,
    barsHold: false
  };
  const sourceId =
    override.sourceId === undefined ? crosspoint.sourceId : override.sourceId;
  const barsHold =
    override.barsHold === undefined ? crosspoint.barsHold : override.barsHold;
  const selected = resolveSource(state, sourceId);
  const barsSource = resolveSource(state, "SRC-BARS");
  const issues = [];
  const loops = detectBackupLoops(state.backups);
  const inLoop = loops.some((loop) => sourceId && loop.includes(sourceId));

  if (inLoop) {
    issues.push({
      code: "BACKUP_LOOP",
      severity: "warning",
      message: "该源位于备份环中，主路失锁时无法完成自动倒换"
    });
  }

  if (selected.status === "backup") {
    issues.push({
      code: "BACKUP_ACTIVE",
      severity: "info",
      message: `主路无信号，已解析到备份源 ${selected.source.shortLabel}`
    });
  }

  if (selected.status === "no-source" || selected.status === "loop") {
    issues.push({
      code: "NO_SOURCE",
      severity: "error",
      message: "交叉点指向的逻辑源没有可用信号"
    });
  }

  const isBars = sourceId === "SRC-BARS";
  const shouldHoldBars = barsHold && !isBars;
  let final = selected;
  let mode = selected.status;

  if (shouldHoldBars) {
    final = barsSource;
    mode = "bars-hold";
    issues.push({
      code: "BARS_HELD",
      severity: "warning",
      message: `画面保持彩条，预选源 ${sources.get(sourceId)?.shortLabel ?? "无"} 未上屏`
    });
  } else if (isBars && selected.status === "primary") {
    mode = "bars";
  }

  return {
    destinationId,
    sourceId,
    selected,
    barsHold: shouldHoldBars,
    final,
    finalSource: final.source,
    finalPort: final.port,
    mode,
    issues,
    isBlocked:
      issues.some((issue) => issue.severity === "error") &&
      final.status !== "primary"
  };
}

export function resolveAllDestinations(state) {
  return Object.fromEntries(
    state.destinations.map((destination) => [
      destination.id,
      resolveDestination(state, destination.id)
    ])
  );
}
