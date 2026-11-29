import test from "node:test";
import assert from "node:assert/strict";

import {
  INITIAL_STATE,
  detectBackupLoops,
  resolveDestination
} from "../src/model.js";

test("held bars resolves to the physical bars port, not the selected camera", () => {
  const result = resolveDestination(INITIAL_STATE, "PGM");

  assert.equal(result.sourceId, "SRC-CAM1");
  assert.equal(result.mode, "bars-hold");
  assert.equal(result.finalSource.id, "SRC-BARS");
  assert.equal(result.finalPort.id, "P04");
  assert.equal(result.finalSource.shortLabel, "BARS");
  assert.equal(result.barsHold, true);
});

test("an offline primary falls through to a live backup source", () => {
  const result = resolveDestination(INITIAL_STATE, "AUX2");

  assert.equal(result.sourceId, "SRC-FEED");
  assert.equal(result.mode, "backup");
  assert.equal(result.finalSource.id, "SRC-VTR");
  assert.equal(result.finalPort.id, "P05");
  assert.equal(result.selected.chain.length, 2);
});

test("a source without signal or backup is blocked", () => {
  const result = resolveDestination(INITIAL_STATE, "CLN");

  assert.equal(result.mode, "no-source");
  assert.equal(result.finalSource, null);
  assert.equal(result.isBlocked, true);
  assert.ok(result.issues.some((issue) => issue.code === "NO_SOURCE"));
});

test("backup loops are reported once with a stable cycle", () => {
  const loops = detectBackupLoops(INITIAL_STATE.backups);

  assert.deepEqual(loops, [["SRC-CAM1", "SRC-CAM2"]]);
});

test("a preview override can hold bars while selecting another source", () => {
  const result = resolveDestination(INITIAL_STATE, "PGM", {
    sourceId: "SRC-CAM3",
    barsHold: true
  });

  assert.equal(result.sourceId, "SRC-CAM3");
  assert.equal(result.selected.chain.at(-1).source.id, "SRC-CAM3");
  assert.equal(result.finalSource.id, "SRC-BARS");
  assert.equal(result.mode, "bars-hold");
});

test("a switch can reveal a no-signal state before it is applied", () => {
  const result = resolveDestination(INITIAL_STATE, "PGM", {
    sourceId: "SRC-RETURN",
    barsHold: false
  });

  assert.equal(result.mode, "no-source");
  assert.equal(result.finalSource, null);
  assert.equal(result.isBlocked, true);
});
