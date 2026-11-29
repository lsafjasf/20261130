export const STAGES = [
  {
    id: "capture",
    code: "CAP",
    name: "采集 / 前级",
    detail: "MIC → ADC",
    baselineMs: 18,
    jitterMs: 2.4,
  },
  {
    id: "encode",
    code: "ENC",
    name: "压缩编码",
    detail: "AAC-LC · 128 kb/s",
    baselineMs: 116,
    jitterMs: 5.2,
  },
  {
    id: "uplink",
    code: "UL",
    name: "上行链路",
    detail: "STUDIO A → CLOUD",
    baselineMs: 208,
    jitterMs: 12.8,
  },
  {
    id: "returnMix",
    code: "MIX",
    name: "远端混音",
    detail: "PROGRAM RETURN",
    baselineMs: 72,
    jitterMs: 3.6,
  },
  {
    id: "downlink",
    code: "DL",
    name: "回送下行",
    detail: "CLOUD → STUDIO A",
    baselineMs: 226,
    jitterMs: 14.1,
  },
  {
    id: "buffer",
    code: "JIT",
    name: "抖动缓冲",
    detail: "ADAPTIVE BUFFER",
    baselineMs: 152,
    jitterMs: 17.5,
  },
  {
    id: "monitor",
    code: "MON",
    name: "监看输出",
    detail: "DAC → FLOOR MONITOR",
    baselineMs: 24,
    jitterMs: 1.8,
  },
];

export const HOST_PROFILES = [
  {
    id: "lin",
    initials: "LC",
    name: "林澈",
    role: "财经主播",
    leadMs: 42,
    reactions: [38, 45, 41, 43, 44, 39, 42, 41],
  },
  {
    id: "zhou",
    initials: "ZL",
    name: "周岚",
    role: "新闻主播",
    leadMs: -18,
    reactions: [-15, -21, -17, -19, -16, -20, -18, -17],
  },
  {
    id: "chen",
    initials: "CM",
    name: "陈默",
    role: "体育解说",
    leadMs: 86,
    reactions: [91, 82, 88, 84, 87, 89, 83, 86],
  },
];

export const DRIFT_POLICY = Object.freeze({
  warnAbsMs: 40,
  invalidAbsMs: 80,
  warnRateMsPerSec: 8,
  invalidRateMsPerSec: 18,
});

export function median(values) {
  if (!values.length) return 0;
  const sorted = [...values].sort((a, b) => a - b);
  const middle = Math.floor(sorted.length / 2);
  return sorted.length % 2
    ? sorted[middle]
    : (sorted[middle - 1] + sorted[middle]) / 2;
}

export function standardDeviation(values) {
  if (values.length < 2) return 0;
  const mean = values.reduce((sum, value) => sum + value, 0) / values.length;
  const variance =
    values.reduce((sum, value) => sum + (value - mean) ** 2, 0) /
    (values.length - 1);
  return Math.sqrt(variance);
}

export function summarizeStage(stage, samples) {
  const measuredMs = Number(median(samples).toFixed(1));
  const spreadMs = Number(standardDeviation(samples).toFixed(1));
  let confidence = "HIGH";
  if (spreadMs >= 8) confidence = "LOW";
  else if (spreadMs >= 3.5) confidence = "MED";

  return {
    ...stage,
    measuredMs,
    spreadMs,
    confidence,
    sampleCount: samples.length,
  };
}

export function summarizeStages(stageSamples) {
  return STAGES.map((stage) => {
    const samples = stageSamples[stage.id] ?? [stage.baselineMs];
    return summarizeStage(stage, samples);
  });
}

export function totalDelay(stages) {
  return Number(
    stages.reduce((sum, stage) => sum + stage.measuredMs, 0).toFixed(1),
  );
}

export function totalSpread(stages) {
  return Number(
    Math.sqrt(
      stages.reduce((sum, stage) => sum + stage.spreadMs ** 2, 0),
    ).toFixed(1),
  );
}

export function deriveCompensation({
  stages,
  hostLeadMs = 0,
  manualTrimMs = 0,
}) {
  const pathMs = totalDelay(stages);
  const compensationMs = Number(
    Math.max(0, pathMs + hostLeadMs + manualTrimMs).toFixed(1),
  );

  return {
    pathMs,
    hostLeadMs,
    manualTrimMs,
    compensationMs,
    residualMs: Number((pathMs + hostLeadMs - compensationMs).toFixed(1)),
  };
}

export function resolveAppliedDelay({
  compensationMs,
  applied = true,
  invalid = false,
}) {
  if (invalid || !applied) {
    return {
      active: false,
      appliedMs: 0,
      reason: invalid ? "void" : "hold",
    };
  }
  return {
    active: true,
    appliedMs: Math.max(0, Number(compensationMs) || 0),
    reason: "active",
  };
}

export function driftFromSamples({
  baselineMs,
  samples,
  policy = DRIFT_POLICY,
}) {
  if (!samples.length) {
    return {
      state: "stable",
      deltaMs: 0,
      rateMsPerSec: 0,
      currentMs: baselineMs,
    };
  }

  const currentMs = Number(samples.at(-1).ms.toFixed(1));
  const deltaMs = Number((currentMs - baselineMs).toFixed(1));
  const first = samples[0];
  const last = samples[samples.length - 1];
  const elapsedSec = Math.max(0.001, (last.at - first.at) / 1000);
  const rateMsPerSec = Number(
    ((last.ms - first.ms) / elapsedSec).toFixed(1),
  );

  const absoluteInvalid = Math.abs(deltaMs) >= policy.invalidAbsMs;
  const rateInvalid = Math.abs(rateMsPerSec) >= policy.invalidRateMsPerSec;
  const absoluteWarning = Math.abs(deltaMs) >= policy.warnAbsMs;
  const rateWarning = Math.abs(rateMsPerSec) >= policy.warnRateMsPerSec;

  let state = "stable";
  if (absoluteInvalid || rateInvalid) state = "invalid";
  else if (absoluteWarning || rateWarning) state = "warning";

  return { state, deltaMs, rateMsPerSec, currentMs };
}

export function driftReason({ deltaMs, rateMsPerSec }, policy = DRIFT_POLICY) {
  if (Math.abs(deltaMs) >= policy.invalidAbsMs) {
    return `绝对漂移 ${signed(deltaMs)} ms 超过 ±${policy.invalidAbsMs} ms 门限`;
  }
  if (Math.abs(rateMsPerSec) >= policy.invalidRateMsPerSec) {
    return `变化率 ${signed(rateMsPerSec)} ms/s 超过 ±${policy.invalidRateMsPerSec} ms/s 门限`;
  }
  if (Math.abs(deltaMs) >= policy.warnAbsMs) {
    return `绝对漂移 ${signed(deltaMs)} ms 已进入预警区`;
  }
  if (Math.abs(rateMsPerSec) >= policy.warnRateMsPerSec) {
    return `变化率 ${signed(rateMsPerSec)} ms/s 已进入预警区`;
  }
  return "链路在补偿有效窗内";
}

export function createSeededSamples({
  baselineMs,
  count = 12,
  spacingMs = 2000,
  endAt = Date.now(),
}) {
  const pattern = [0.4, -0.8, 1.2, -0.3, 0.9, -1.1, 0.6, -0.5, 1.4, -0.9, 0.3, -0.2];
  return Array.from({ length: count }, (_, index) => {
    const noise = pattern[index % pattern.length];
    return {
      at: endAt - (count - index - 1) * spacingMs,
      ms: Number((baselineMs + noise).toFixed(1)),
    };
  });
}

export function signed(value) {
  const rounded = Number(value.toFixed(1));
  return rounded > 0 ? `+${rounded}` : `${rounded}`;
}

export function formatMs(value, digits = 0) {
  return `${Number(value).toFixed(digits)} ms`;
}
