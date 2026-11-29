import { RtpDeduplicator, type MixedAudioPacket } from "./index.js";

const SAMPLE_RATE = 48_000;
const FRAME_SAMPLES = 480;
const SSRC = 0xa1b2c3d4;

function packet(
  sequenceNumber: number,
  localFrame: number,
  arrivalTimeMs: number,
  amplitude: number,
): MixedAudioPacket {
  return {
    ssrc: SSRC,
    sequenceNumber,
    rtpTimestamp: localFrame * FRAME_SAMPLES,
    localStartSample: localFrame * FRAME_SAMPLES,
    sampleRate: SAMPLE_RATE,
    samples: new Float32Array(FRAME_SAMPLES).fill(amplitude),
    arrivalTimeMs,
  };
}

const dedup = new RtpDeduplicator();
const arrivals: readonly MixedAudioPacket[] = [
  packet(4_000, 0, 0, 0.4),
  packet(4_001, 1, 20, 0.35),
  packet(4_000, 5, 24, 0.4),
  packet(4_003, 3, 40, 0.3),
  packet(4_002, 2, 45, 0),
  packet(4_004, 4, 60, 1e-7),
  packet(4_010, 20, 180, 0.5),
  packet(0, 400, 4_000, 0.25),
  packet(4_010, 20, 4_020, 0.5),
];

for (const incoming of arrivals) {
  const result = dedup.process(incoming);
  const events = result.eventIds
    .map((id) => dedup.evidence().find((event) => event.id === id)?.kind)
    .filter((kind) => kind !== undefined);
  console.log(
    [
      `seq=${incoming.sequenceNumber}`,
      `local=${incoming.localStartSample}`,
      `decision=${result.disposition}`,
      `evidence=${events.join(",") || "-"}`,
    ].join(" "),
  );
}

console.log("\nstats", dedup.getStats());
console.log(
  "reconnect evidence",
  JSON.stringify(
    dedup
      .exportEvidence()
      .events.filter((event) => event.kind === "reconnected"),
    null,
    2,
  ),
);
