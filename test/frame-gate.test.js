import test from "node:test";
import assert from "node:assert/strict";

import { FrameGate } from "../src/frame-gate.js";

test("recovery gate rejects old session, sequence and arrival frames", () => {
  const rejections = [];
  const gate = new FrameGate({
    onReject: ({ reason }) => rejections.push(reason),
  });

  gate.arm({ sessionId: "s1", floorSequence: 10, at: 100 });
  assert.equal(
    gate.accept({ sessionId: "s1", sequence: 11, receivedAt: 110 }),
    true,
  );

  gate.arm({ sessionId: "s2", floorSequence: 20, at: 1_000 });
  assert.equal(
    gate.accept({ sessionId: "s1", sequence: 12, receivedAt: 1_010 }),
    false,
  );
  assert.equal(
    gate.accept({ sessionId: "s2", sequence: 20, receivedAt: 1_010 }),
    false,
  );
  assert.equal(
    gate.accept({ sessionId: "s2", sequence: 21, receivedAt: 999 }),
    false,
  );
  assert.equal(
    gate.accept({ sessionId: "s2", sequence: 21, receivedAt: 1_001 }),
    true,
  );

  assert.deepEqual(rejections, [
    "stale-session",
    "stale-sequence",
    "stale-arrival",
  ]);
});

test("closing the gate prevents queued frames from being displayed", () => {
  const gate = new FrameGate();
  gate.arm({ sessionId: "s1", floorSequence: 0, at: 0 });
  gate.close();

  assert.equal(
    gate.accept({ sessionId: "s1", sequence: 1, receivedAt: 10 }),
    false,
  );
});
