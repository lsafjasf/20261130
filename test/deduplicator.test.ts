import assert from "node:assert/strict";
import test from "node:test";
import {
  RtpDeduplicator,
  sequenceDistance,
  type MixedAudioPacket,
} from "../src/index.js";

const RATE = 48_000;
const FRAME = 480;

function packet(
  sequenceNumber: number,
  localFrame: number,
  options: {
    readonly ssrc?: number;
    readonly value?: number;
    readonly arrivalTimeMs?: number;
  } = {},
): MixedAudioPacket {
  return {
    ssrc: options.ssrc ?? 0x1122_3344,
    sequenceNumber,
    rtpTimestamp: localFrame * FRAME,
    localStartSample: localFrame * FRAME,
    sampleRate: RATE,
    samples: new Float32Array(FRAME).fill(options.value ?? 0),
    ...(options.arrivalTimeMs === undefined
      ? {}
      : { arrivalTimeMs: options.arrivalTimeMs }),
  };
}

test("suppresses an RTP retransmission even when the mixer moved it later", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(100, 0)).accepted, true);
  assert.equal(dedup.process(packet(101, 1)).accepted, true);

  const movedRetransmission = {
    ...packet(100, 3),
    rtpTimestamp: 0,
  };
  const result = dedup.process(movedRetransmission);

  assert.equal(result.accepted, false);
  assert.equal(result.disposition, "duplicate-rtp-sequence");
  assert.equal(dedup.getStats().packetsAccepted, 2);
  assert.equal(dedup.getStats().duplicatesSuppressed, 1);
});

test("suppresses a rewritten sequence at an already occupied sample interval", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(200, 10)).accepted, true);

  const result = dedup.process({
    ...packet(201, 10),
    rtpTimestamp: 10 * FRAME + FRAME,
  });
  assert.equal(result.accepted, false);
  assert.equal(result.disposition, "duplicate-local-position");
  assert.equal(dedup.getStats().duplicatesSuppressed, 1);
});

test("suppresses a renumbered source frame before reconnect detection", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(300, 0)).accepted, true);

  const result = dedup.process({
    ...packet(301, 300),
    rtpTimestamp: 0,
    arrivalTimeMs: 10_000,
  });
  assert.equal(result.accepted, false);
  assert.equal(result.disposition, "duplicate-source-timestamp");
  assert.equal(dedup.getStats().reconnects, 0);
});

test("never uses amplitude or silence as a deletion rule", () => {
  const dedup = new RtpDeduplicator();
  const silence = dedup.process(packet(1, 0, { value: 0 }));
  const veryQuiet = dedup.process(packet(2, 1, { value: 1e-9 }));
  const loud = dedup.process(packet(3, 2, { value: 1 }));

  assert.deepEqual(
    [silence.accepted, veryQuiet.accepted, loud.accepted],
    [true, true, true],
  );
  assert.equal(dedup.getStats().duplicatesSuppressed, 0);
});

test("tracks a reordered packet and closes the observed sequence gap", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(10, 0)).accepted, true);
  assert.equal(dedup.process(packet(12, 2)).accepted, true);
  assert.equal(dedup.process(packet(11, 1)).accepted, true);
  assert.equal(dedup.process(packet(13, 3)).accepted, true);

  const kinds = dedup.evidence().map((event) => event.kind);
  assert.ok(kinds.includes("sequence-gap"));
  assert.ok(kinds.includes("gap-filled"));
  assert.equal(
    dedup
      .evidence()
      .find((event) => event.kind === "sequence-gap")?.gap?.rtpPackets,
    1,
  );
});

test("marks a late packet as reordered when it fills no tracked gap", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(30, 10)).accepted, true);
  assert.equal(dedup.process(packet(29, 9)).accepted, true);

  const reordered = dedup
    .evidence()
    .find((event) => event.kind === "reordered-packet");
  assert.ok(reordered);
  assert.equal(reordered.packet.sequenceNumber, 29);
  assert.equal(reordered.previous?.sequenceNumber, 30);
});

test("keeps continuity evidence across reconnect and rejects old packets", () => {
  const dedup = new RtpDeduplicator();
  dedup.process(packet(1_000, 0, { arrivalTimeMs: 0 }));
  dedup.process(packet(1_001, 1, { arrivalTimeMs: 20 }));

  const afterDisconnect = dedup.process(
    packet(0, 300, { arrivalTimeMs: 3_500 }),
  );
  assert.equal(afterDisconnect.accepted, true);

  const reconnect = dedup
    .evidence()
    .find((event) => event.kind === "reconnected");
  assert.ok(reconnect);
  assert.equal(reconnect.epoch, 1);
  assert.equal(reconnect.previous?.sequenceNumber, 1_001);
  assert.equal(reconnect.packet.sequenceNumber, 0);
  assert.ok(reconnect.reasons?.includes("local-gap"));
  assert.ok(reconnect.reasons?.includes("sequence-reset"));
  assert.ok((reconnect.gap?.localSamples ?? 0) > RATE);

  const oldPacket = dedup.process({
    ...packet(1_001, 1),
    arrivalTimeMs: 3_520,
  });
  assert.equal(oldPacket.accepted, false);
  assert.equal(oldPacket.disposition, "duplicate-rtp-sequence");

  const movedOldPacket = dedup.process({
    ...packet(1_001, 0),
    rtpTimestamp: 123_456,
    arrivalTimeMs: 3_540,
  });
  assert.equal(movedOldPacket.accepted, false);
  assert.equal(movedOldPacket.disposition, "duplicate-rtp-sequence");

  const archivedSourceFrame = dedup.process({
    ...packet(2_000, 0),
    rtpTimestamp: FRAME,
    arrivalTimeMs: 3_560,
  });
  assert.equal(archivedSourceFrame.accepted, false);
  assert.equal(archivedSourceFrame.disposition, "duplicate-source-timestamp");

  const evidence = dedup.exportEvidence();
  assert.equal(evidence.summary.reconnects, 1);
  assert.ok(
    evidence.events.some(
      (event) =>
        event.kind === "reconnected" &&
        event.previous?.sequenceNumber === 1_001 &&
        event.packet.sequenceNumber === 0,
    ),
  );
});

test("detects a reconnect when arrival gap accompanies a local rebase", () => {
  const dedup = new RtpDeduplicator();
  dedup.process(packet(50, 100, { arrivalTimeMs: 0 }));

  const firstAfterRebase = dedup.process(
    packet(51, 0, { arrivalTimeMs: 4_000 }),
  );
  assert.equal(firstAfterRebase.accepted, true);

  const reconnect = dedup
    .evidence()
    .find((event) => event.kind === "reconnected");
  assert.ok(reconnect?.reasons?.includes("arrival-gap"));
  assert.equal(reconnect?.epoch, 1);
});

test("handles 16-bit sequence wrap without a false reconnect", () => {
  const dedup = new RtpDeduplicator();
  assert.equal(dedup.process(packet(65_535, 0)).accepted, true);
  assert.equal(dedup.process(packet(0, 1)).accepted, true);

  assert.equal(dedup.getStats().reconnects, 0);
  assert.equal(
    dedup.evidence().some((event) => event.kind === "reconnected"),
    false,
  );
  assert.equal(sequenceDistance(0, 65_535), 1);
});

test("returns an invalid result without reading sample values", () => {
  const dedup = new RtpDeduplicator();
  const result = dedup.process({
    ...packet(1, 0),
    localStartSample: -1,
  });

  assert.equal(result.accepted, false);
  assert.equal(result.disposition, "invalid-packet");
  assert.equal(dedup.getStats().packetsAccepted, 0);
  assert.equal(dedup.evidence().length, 0);
});
