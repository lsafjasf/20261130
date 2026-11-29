import test from "node:test";
import assert from "node:assert/strict";

import {
  DRIFT_POLICY,
  STAGES,
  deriveCompensation,
  driftFromSamples,
  driftReason,
  median,
  resolveAppliedDelay,
  standardDeviation,
  summarizeStages,
  totalDelay,
  totalSpread,
} from "../src/model.js";

const offsets = [-0.4, -0.3, -0.2, -0.1, 0.1, 0.2, 0.3, 0.4];

function stableSamples() {
  return Object.fromEntries(
    STAGES.map((stage) => [
      stage.id,
      offsets.map((offset) => stage.baselineMs + offset * stage.jitterMs),
    ]),
  );
}

test("median and standard deviation reject a single outlier", () => {
  assert.equal(median([12, 14, 99, 13, 15]), 14);
  const deviation = standardDeviation([10, 10, 10, 10]);
  assert.equal(deviation, 0);
});

test("stage medians add up to the capture-to-monitor baseline", () => {
  const stages = summarizeStages(stableSamples());
  assert.equal(stages.length, 7);
  assert.equal(totalDelay(stages), 816);
  assert.ok(totalSpread(stages) > 0);
  assert.ok(stages.every((stage) => stage.sampleCount === 8));
});

test("personal compensation includes the host's early reaction", () => {
  const stages = summarizeStages(stableSamples());
  const earlyHost = deriveCompensation({ stages, hostLeadMs: 42 });
  const lateHost = deriveCompensation({ stages, hostLeadMs: -18 });

  assert.equal(earlyHost.pathMs, 816);
  assert.equal(earlyHost.compensationMs, 858);
  assert.equal(lateHost.compensationMs, 798);
  assert.equal(earlyHost.residualMs, 0);
});

test("manual trim is reflected in the signed output", () => {
  const stages = summarizeStages(stableSamples());
  const result = deriveCompensation({
    stages,
    hostLeadMs: 42,
    manualTrimMs: -7,
  });

  assert.equal(result.compensationMs, 851);
  assert.equal(result.residualMs, 7);
});

test("small telemetry variation stays inside the guard band", () => {
  const samples = [
    { at: 0, ms: 816.5 },
    { at: 2000, ms: 815.8 },
    { at: 4000, ms: 816.9 },
  ];
  const result = driftFromSamples({ baselineMs: 816, samples });

  assert.equal(result.state, "stable");
  assert.ok(Math.abs(result.deltaMs) < DRIFT_POLICY.warnAbsMs);
});

test("absolute drift beyond 40 ms warns but does not revoke", () => {
  const samples = [
    { at: 0, ms: 816 },
    { at: 5000, ms: 861 },
  ];
  const result = driftFromSamples({ baselineMs: 816, samples });

  assert.equal(result.state, "warning");
  assert.match(driftReason(result), /预警区/);
});

test("absolute drift beyond 80 ms invalidates compensation", () => {
  const samples = [
    { at: 0, ms: 816 },
    { at: 5000, ms: 898 },
  ];
  const result = driftFromSamples({ baselineMs: 816, samples });

  assert.equal(result.state, "invalid");
  assert.match(driftReason(result), /超过 ±80 ms 门限/);
});

test("fast link movement invalidates even before 80 ms absolute drift", () => {
  const samples = [
    { at: 0, ms: 816 },
    { at: 1000, ms: 842 },
  ];
  const result = driftFromSamples({ baselineMs: 816, samples });

  assert.equal(result.deltaMs, 26);
  assert.equal(result.state, "invalid");
  assert.match(driftReason(result), /变化率/);
});

test("negative drift uses the same absolute guard thresholds", () => {
  const samples = [
    { at: 0, ms: 816 },
    { at: 4000, ms: 811 },
    { at: 8000, ms: 730 },
  ];
  const result = driftFromSamples({ baselineMs: 816, samples });

  assert.equal(result.state, "invalid");
  assert.equal(result.deltaMs, -86);
});

test("invalid compensation is fail-closed to zero applied delay", () => {
  assert.deepEqual(
    resolveAppliedDelay({ compensationMs: 858, applied: true, invalid: false }),
    { active: true, appliedMs: 858, reason: "active" },
  );
  assert.deepEqual(
    resolveAppliedDelay({ compensationMs: 858, applied: true, invalid: true }),
    { active: false, appliedMs: 0, reason: "void" },
  );
  assert.deepEqual(
    resolveAppliedDelay({ compensationMs: 858, applied: false, invalid: false }),
    { active: false, appliedMs: 0, reason: "hold" },
  );
});
