import test from "node:test";
import assert from "node:assert/strict";

import { InputSignalController } from "../src/signal-controller.js";
import { Phase, RouteState } from "../src/input-health.js";

test("controller closes on confirmed offline and only displays post-recovery frames", () => {
  const displayed = [];
  const controller = new InputSignalController({
    id: "cam-1",
    route: async () => ({ status: "online" }),
    now: () => 0,
    onFrame: ({ sequence }) => displayed.push(sequence),
  });

  controller.applyRoute(
    { status: "online", sessionId: "s1", headSequence: 100 },
    0,
  );
  assert.equal(
    controller.receiveFrame({
      sessionId: "s1",
      sequence: 101,
      receivedAt: 10,
    }),
    true,
  );
  controller.tick(600);
  assert.equal(controller.snapshot().phase, Phase.LIVE);

  controller.applyRoute({ status: "offline" }, 1_000);
  controller.applyRoute({ status: "offline" }, 1_800);
  controller.tick(3_600);
  assert.equal(controller.snapshot().phase, Phase.OFFLINE);
  assert.equal(controller.snapshot().gate.open, false);

  controller.applyRoute(
    { status: "online", sessionId: "s2", headSequence: 500 },
    4_000,
  );
  assert.equal(controller.snapshot().phase, Phase.RECOVERING);

  assert.equal(
    controller.receiveFrame({
      sessionId: "s1",
      sequence: 102,
      receivedAt: 4_010,
    }),
    false,
  );
  assert.equal(
    controller.receiveFrame({
      sessionId: "s2",
      sequence: 500,
      receivedAt: 4_020,
    }),
    false,
  );
  assert.equal(
    controller.receiveFrame({
      sessionId: "s2",
      sequence: 501,
      receivedAt: 4_030,
    }),
    true,
  );
  assert.equal(
    controller.receiveFrame({
      sessionId: "s2",
      sequence: 502,
      receivedAt: 4_100,
    }),
    true,
  );
  controller.tick(5_600);
  controller.receiveFrame({
    sessionId: "s2",
    sequence: 503,
    receivedAt: 5_650,
  });
  controller.tick(5_700);

  assert.equal(controller.snapshot().phase, Phase.LIVE);
  assert.deepEqual(displayed, [101, 501, 502, 503]);
});

test("route timeout leaves a live gate and playback untouched", () => {
  const controller = new InputSignalController({
    id: "cam-1",
    route: async () => ({ status: "online" }),
    now: () => 0,
  });
  controller.applyRoute(
    { status: "online", sessionId: "s1", headSequence: 10 },
    0,
  );
  controller.receiveFrame({
    sessionId: "s1",
    sequence: 11,
    receivedAt: 20,
  });
  controller.tick(600);
  const openBefore = controller.snapshot().gate.open;

  controller.applyRoute({ status: "timeout" }, 1_000);
  controller.receiveFrame({
    sessionId: "s1",
    sequence: 12,
    receivedAt: 1_100,
  });
  controller.applyRoute({ status: "timeout" }, 2_000);
  controller.tick(2_020);

  assert.equal(controller.snapshot().gate.open, openBefore);
  assert.equal(controller.snapshot().routeState, RouteState.TIMEOUT);
  assert.equal(controller.snapshot().phase, Phase.LIVE);
});
