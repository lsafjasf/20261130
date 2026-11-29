import assert from "node:assert/strict";
import test from "node:test";

import {
  createSampleScene,
  detectIssues,
  eventClips,
  eventSegments,
  framesToTimecode,
  issueSummary,
  parseReplayJson,
  replayJson,
  sceneStats,
  spottingCsv,
  spottingRows,
  validateScene,
} from "../js/model.js";

test("sample scene exposes clips, cuts and many-to-many relations", () => {
  const scene = createSampleScene();
  const stats = sceneStats(scene);

  assert.equal(stats.clipCount, 3);
  assert.equal(stats.boundaryCount, 2);
  assert.equal(stats.actionCount, 6);
  assert.equal(stats.eventCount, 8);
  assert.equal(stats.crossingCount, 3);
  assert.ok(stats.relationCount > stats.actionCount + stats.eventCount);
});

test("detects orphan actions, orphan events and duplicate triggers", () => {
  const issues = detectIssues(createSampleScene());
  const summary = issueSummary(issues);

  assert.deepEqual(
    issues.map((issue) => `${issue.type}:${issue.entityId}`),
    [
      "orphan-action:a-05",
      "orphan-event:e-08",
      "duplicate-trigger:e-01",
    ],
  );
  assert.deepEqual(summary, {
    total: 3,
    errors: 1,
    warnings: 2,
    infos: 0,
  });
});

test("a fully linked scene reports no review issues", () => {
  const scene = createSampleScene();
  const orphanAction = scene.actions.find((action) => action.id === "a-05");
  const orphanEvent = scene.events.find((event) => event.id === "e-08");
  orphanEvent.actionIds.push(orphanAction.id);
  scene.events = scene.events.filter((event) => event.id !== "e-06");

  assert.deepEqual(detectIssues(scene), []);
});

test("crossing sounds are split into per-clip conform segments", () => {
  const scene = createSampleScene();
  const door = scene.events.find((event) => event.id === "e-02");
  const rain = scene.events.find((event) => event.id === "e-04");
  const doorSegments = eventSegments(scene, door);
  const rainSegments = eventSegments(scene, rain);

  assert.equal(eventClips(scene, door).length, 2);
  assert.equal(doorSegments.length, 2);
  assert.equal(doorSegments[0].clip.id, "clip-01");
  assert.equal(doorSegments[1].clip.id, "clip-02");
  assert.equal(doorSegments[1].clipInFrame, 0);
  assert.equal(doorSegments[0].crossedBoundaries[0].id, "b-01");
  assert.equal(rainSegments.length, 3);
});

test("spotting rows have stable cue ids and replayable clip-local time", () => {
  const scene = createSampleScene();
  const rows = spottingRows(scene);
  const doorRows = rows.filter((row) => row.eventId === "e-02");

  assert.equal(rows.length, 12);
  assert.equal(new Set(rows.map((row) => row.cueId)).size, rows.length);
  assert.equal(doorRows[1].clipInTc, framesToTimecode(0, scene.fps));
  assert.equal(doorRows[1].clipOutTc, framesToTimecode(18, scene.fps));
  assert.equal(doorRows[0].crossedBoundaryIds, "b-01");
  assert.equal(doorRows[0].actionNames, "右手推开铁门");
});

test("CSV includes conform and review columns", () => {
  const csv = spottingCsv(createSampleScene());
  const lines = csv.split("\r\n");

  assert.equal(lines[0].split(",")[0], "cue_id");
  assert.match(lines[0], /crossed_boundaries/);
  assert.match(lines[0], /review_flags/);
  assert.equal(lines.length, 13);
  assert.match(lines[1], /^E-01-01,e-01/);
});

test("replay JSON round-trips scene relationships and spot rows", () => {
  const scene = createSampleScene();
  const restored = parseReplayJson(replayJson(scene));

  assert.equal(restored.id, scene.id);
  assert.equal(restored.events.length, scene.events.length);
  assert.equal(restored.boundaries.length, scene.boundaries.length);
  assert.deepEqual(
    restored.events.find((event) => event.id === "e-04").actionIds,
    ["a-01", "a-02", "a-03", "a-04"],
  );
  assert.equal(spottingRows(restored).length, 12);
});

test("rejects a scene with dangling boundary references", () => {
  const scene = createSampleScene();
  scene.events[0].boundaryIds.push("b-missing");
  const result = validateScene(scene);

  assert.equal(result.valid, false);
  assert.match(result.errors.join("\n"), /b-missing/);
});
