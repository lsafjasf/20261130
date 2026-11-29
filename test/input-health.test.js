import test from "node:test";
import assert from "node:assert/strict";

import { InputHealth, Phase, RouteState } from "../src/input-health.js";

function onlineInput() {
  const health = new InputHealth({ now: () => 0 });
  health.routeOnline({ sessionId: "camera-a:1", at: 0 });
  health.recordFrame({ sequence: 1, at: 0 });
  health.tick(500);
  assert.equal(health.phase, Phase.LIVE);
  return health;
}

test("short frame gaps refresh without becoming disconnected", () => {
  const health = onlineInput();

  health.tick(900);
  assert.equal(health.phase, Phase.LIVE);

  health.tick(1_100);
  assert.equal(health.phase, Phase.REFRESHING);
  assert.equal(health.reason, "frame-gap");
  assert.notEqual(health.phase, Phase.OFFLINE);

  health.recordFrame({ sequence: 2, at: 1_150 });
  assert.equal(health.phase, Phase.REFRESHING);
  health.tick(1_500);
  assert.equal(health.phase, Phase.REFRESHING);
  health.tick(1_650);
  assert.equal(health.phase, Phase.LIVE);
});

test("one explicit offline response is not enough to show No Signal", () => {
  const health = onlineInput();

  health.routeOffline({ at: 600 });
  health.tick(5_000);

  assert.equal(health.routeState, RouteState.OFFLINE);
  assert.equal(health.offlineConfirmations, 1);
  assert.equal(health.phase, Phase.REFRESHING);
});

test("sustained explicit offline evidence enters offline after hysteresis", () => {
  const health = onlineInput();

  health.routeOffline({ at: 600 });
  health.routeOffline({ at: 1_400 });
  health.tick(2_200);
  assert.notEqual(health.phase, Phase.OFFLINE);

  health.tick(3_100);
  assert.equal(health.phase, Phase.OFFLINE);
  assert.equal(health.reason, "source-offline");
});

test("route query timeout is distinct and never counts as source offline", () => {
  const health = new InputHealth({ now: () => 0 });

  health.routeTimeout({ at: 100 });
  assert.equal(health.routeState, RouteState.UNKNOWN);

  health.routeTimeout({ at: 200 });
  assert.equal(health.routeState, RouteState.TIMEOUT);
  assert.equal(health.phase, Phase.ROUTE_TIMEOUT);
  assert.equal(health.offlineConfirmations, 0);
  assert.notEqual(health.phase, Phase.OFFLINE);
});

test("incoming frames veto contradictory offline responses", () => {
  const health = onlineInput();

  for (let at = 600; at <= 2_000; at += 500) {
    health.routeOffline({ at });
    health.recordFrame({ sequence: at, at: at + 80 });
    health.tick(at + 100);
  }
  health.tick(4_000);

  assert.notEqual(health.phase, Phase.OFFLINE);
  assert.equal(health.offlineConfirmations, 0);
});

test("a single offline response that clears does not trigger recovery UI", () => {
  const health = onlineInput();

  health.routeOffline({ at: 600 });
  health.routeOnline({ sessionId: "camera-a:1", at: 1_000 });
  health.recordFrame({ sequence: 2, at: 1_050 });
  health.tick(1_200);

  assert.equal(health.phase, Phase.LIVE);
  assert.equal(health.recoveryStartedAt, null);
});

test("route timeout does not interrupt a still-flowing live stream", () => {
  const health = onlineInput();

  for (let at = 600; at <= 2_000; at += 100) {
    health.recordFrame({ sequence: at, at });
    health.routeTimeout({ at });
    health.tick(at + 20);
  }

  assert.equal(health.routeState, RouteState.TIMEOUT);
  assert.equal(health.phase, Phase.LIVE);
  assert.equal(health.offlineConfirmations, 0);
});

test("recovery requires a healthy route, two fresh frames and a hold period", () => {
  const health = onlineInput();
  health.routeOffline({ at: 600 });
  health.routeOffline({ at: 1_400 });
  health.tick(3_100);
  assert.equal(health.phase, Phase.OFFLINE);

  health.routeOnline({ sessionId: "camera-a:2", at: 4_000 });
  assert.equal(health.phase, Phase.RECOVERING);

  health.recordFrame({ sequence: 1, at: 4_100 });
  health.tick(4_700);
  assert.equal(health.phase, Phase.RECOVERING);

  health.recordFrame({ sequence: 2, at: 4_800 });
  health.tick(5_400);
  assert.equal(health.phase, Phase.RECOVERING);

  health.recordFrame({ sequence: 3, at: 5_600 });
  health.tick(5_700);
  assert.equal(health.phase, Phase.LIVE);
});

test("a new source session resets sequence tracking without resuming stale frames", () => {
  const health = onlineInput();
  health.routeOffline({ at: 600 });
  health.routeOffline({ at: 1_400 });
  health.tick(3_100);

  health.routeOnline({ sessionId: "camera-a:2", at: 4_000 });
  assert.equal(
    health.recordFrame({ sequence: 1, at: 4_100 }),
    true,
  );
});
