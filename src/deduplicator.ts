import { ContinuityLedger } from "./evidence.js";
import {
  isUint16,
  isUint32,
  nextSequence,
  sequenceDistance,
  timestampDistance,
  toUint16,
} from "./sequence.js";
import {
  advanceEpoch,
  createStreamState,
  findPlacementOverlap,
  overlapSamples,
  packetIdentity,
  recordAccepted,
  trackedPacket,
  type StreamState,
  type TrackedPacket,
} from "./state.js";
import type {
  ContinuityEvent,
  DedupeDisposition,
  DedupeResult,
  DeduplicatorOptions,
  DeduplicatorStats,
  DisconnectReason,
  EvidenceExport,
  GapEvidence,
  MixedAudioPacket,
} from "./types.js";

interface ResolvedOptions {
  readonly reorderWindow: number;
  readonly disconnectAfterMissingPackets: number;
  readonly disconnectAfterLocalGapMs: number;
  readonly disconnectAfterArrivalMs: number;
  readonly placementOverlapToleranceSamples: number;
  readonly placementOverlapRatio: number;
  readonly maxPacketHistory: number;
  readonly maxEvidenceRecords: number;
  readonly recordDuplicates: boolean;
}

const DEFAULTS: ResolvedOptions = {
  reorderWindow: 128,
  disconnectAfterMissingPackets: 500,
  disconnectAfterLocalGapMs: 2_000,
  disconnectAfterArrivalMs: 2_000,
  placementOverlapToleranceSamples: 0,
  placementOverlapRatio: 0.5,
  maxPacketHistory: 4_096,
  maxEvidenceRecords: Number.POSITIVE_INFINITY,
  recordDuplicates: true,
};

/**
 * Deduplicates already-decoded browser-mixer packets by RTP identity and local
 * sample placement. Audio amplitudes are never inspected or gated.
 */
export class RtpDeduplicator {
  private readonly options: ResolvedOptions;
  private readonly streams = new Map<number, StreamState>();
  private readonly ledger: ContinuityLedger;
  private packetsSeen = 0;
  private packetsAccepted = 0;
  private duplicatesSuppressed = 0;
  private reconnectCount = 0;

  public constructor(options: DeduplicatorOptions = {}) {
    this.options = resolveOptions(options);
    this.ledger = new ContinuityLedger(this.options.maxEvidenceRecords);
  }

  public process(packet: MixedAudioPacket): DedupeResult {
    this.packetsSeen += 1;
    const invalid = validatePacket(packet);
    if (invalid !== undefined) {
      return { accepted: false, disposition: "invalid-packet", eventIds: [] };
    }

    const state = this.getStream(packet.ssrc, packet.sampleRate);
    const current = trackedPacket(packet);
    const sequence = packet.sequenceNumber;

    const retransmission = state.sequenceIndex.get(sequence);
    if (retransmission !== undefined) {
      return this.rejectDuplicate(
        state,
        state.epoch,
        current,
        retransmission,
        "duplicate-rtp-sequence",
        "RTP sequence was already accepted in this continuity epoch",
      );
    }

    const archived = state.archive?.sequenceIndex.get(sequence);
    if (
      archived !== undefined &&
      archived.identity.rtpTimestamp === packet.rtpTimestamp
    ) {
      return this.rejectDuplicate(
        state,
        state.archive?.epoch ?? state.epoch,
        current,
        archived,
        "duplicate-rtp-sequence",
        "RTP packet belongs to the pre-reconnect continuity epoch",
      );
    }
    if (
      archived !== undefined &&
      state.archive?.localHighWaterEnd !== undefined &&
      current.identity.localStartSample <=
        state.archive.localHighWaterEnd &&
      state.localHighWaterEnd !== undefined &&
      current.identity.localStartSample < state.localHighWaterEnd
    ) {
      return this.rejectDuplicate(
        state,
        state.archive.epoch,
        current,
        archived,
        "duplicate-rtp-sequence",
        "stale packet falls inside the pre-reconnect local timeline",
      );
    }

    const timestampDuplicate = state.timestampIndex.get(packet.rtpTimestamp);
    if (timestampDuplicate !== undefined) {
      return this.rejectDuplicate(
        state,
        state.epoch,
        current,
        timestampDuplicate,
        "duplicate-source-timestamp",
        "RTP timestamp was already placed on this local timeline",
      );
    }

    const archivedTimestamp =
      state.archive?.timestampIndex.get(packet.rtpTimestamp);
    if (archivedTimestamp !== undefined) {
      return this.rejectDuplicate(
        state,
        state.archive?.epoch ?? state.epoch,
        current,
        archivedTimestamp,
        "duplicate-source-timestamp",
        "RTP timestamp belongs to the pre-reconnect continuity epoch",
      );
    }

    const reasons = this.detectReconnect(state, current);
    const eventIds: number[] = [];
    const reconnected = reasons.length > 0;
    let previous: TrackedPacket | undefined = state.lastAccepted;

    if (reconnected) {
      this.reconnectCount += 1;
      const oldEpoch = state.epoch;
      const gap = this.reconnectGap(state, current);
      advanceEpoch(state, current.sampleRate);
      const event = this.ledger.append({
        kind: "reconnected",
        ssrc: current.identity.ssrc,
        epoch: state.epoch,
        packet: current.identity,
        ...(previous === undefined ? {} : { previous: previous.identity }),
        ...(gap === undefined ? {} : { gap }),
        reasons,
        detail: `continuity epoch ${oldEpoch} -> ${state.epoch}`,
      });
      eventIds.push(event.id);
      previous = undefined;
    }

    const overlaps = findPlacementOverlap(
      state.placements,
      current.identity.localStartSample,
      current.identity.localEndSample,
    );
    const placementDuplicate = overlaps.find((candidate) =>
      isPlacementDuplicate(current, candidate, this.options),
    );
    if (placementDuplicate !== undefined) {
      return this.rejectDuplicate(
        state,
        state.epoch,
        current,
        placementDuplicate,
        "duplicate-local-position",
        "local sample interval is already occupied",
        eventIds,
      );
    }

    if (this.isStale(state, current)) {
      const stale = this.ledger.append({
        kind: "stale-packet",
        ssrc: current.identity.ssrc,
        epoch: state.epoch,
        packet: current.identity,
        ...(state.lastAccepted === undefined
          ? {}
          : { previous: state.lastAccepted.identity }),
        disposition: "stale-sequence",
        detail: "sequence rewind exceeds reorder window without a reconnect",
      });
      eventIds.push(stale.id);
      return {
        accepted: false,
        disposition: "stale-sequence",
        eventIds,
      };
    }

    if (!reconnected) {
      this.recordAcceptedContinuity(state, current, overlaps, eventIds);
    }
    recordAccepted(state, current, this.options.maxPacketHistory);
    if (
      state.archive !== undefined &&
      state.archiveAcceptedPackets >= this.options.reorderWindow
    ) {
      state.archive = undefined;
    }
    this.packetsAccepted += 1;
    return {
      accepted: true,
      disposition: "accepted",
      eventIds,
      packet,
    };
  }

  public getStats(): DeduplicatorStats {
    return {
      packetsSeen: this.packetsSeen,
      packetsAccepted: this.packetsAccepted,
      duplicatesSuppressed: this.duplicatesSuppressed,
      reconnects: this.reconnectCount,
      evidenceEvents: this.ledger.all().length,
    };
  }

  public evidence(): readonly ContinuityEvent[] {
    return this.ledger.all();
  }

  public exportEvidence(): EvidenceExport {
    return this.ledger.export();
  }

  private getStream(ssrc: number, sampleRate: number): StreamState {
    const existing = this.streams.get(ssrc);
    if (existing !== undefined) {
      return existing;
    }
    const created = createStreamState(ssrc, sampleRate);
    this.streams.set(ssrc, created);
    return created;
  }

  private detectReconnect(
    state: StreamState,
    current: TrackedPacket,
  ): readonly DisconnectReason[] {
    const anchor = state.highestSequence ?? state.lastAccepted;
    if (anchor === undefined) {
      return state.sampleRate === current.sampleRate
        ? []
        : ["sample-rate-change"];
    }

    const reasons = new Set<DisconnectReason>();
    if (state.sampleRate !== current.sampleRate) {
      reasons.add("sample-rate-change");
    }

    const sequenceDelta = sequenceDistance(
      current.identity.sequenceNumber,
      anchor.identity.sequenceNumber,
    );
    const localAnchorEnd =
      state.localHighWaterEnd ?? anchor.identity.localEndSample;
    const localGap = current.identity.localStartSample - localAnchorEnd;
    const missingPackets = sequenceDelta > 1 ? sequenceDelta - 1 : 0;

    if (
      sequenceDelta < -this.options.reorderWindow &&
      localGap >= 0
    ) {
      reasons.add("sequence-reset");
    }
    if (missingPackets >= this.options.disconnectAfterMissingPackets) {
      reasons.add("sequence-reset");
    }

    const localDisconnectSamples =
      (current.sampleRate * this.options.disconnectAfterLocalGapMs) / 1_000;
    if (localGap >= localDisconnectSamples) {
      reasons.add("local-gap");
    }

    const previousArrival = state.lastAccepted?.arrivalTimeMs;
    const currentArrival = current.arrivalTimeMs;
    if (
      previousArrival !== undefined &&
      currentArrival !== undefined &&
      currentArrival - previousArrival >= this.options.disconnectAfterArrivalMs
    ) {
      reasons.add("arrival-gap");
    }

    const timestampAnchor = state.highestTimestamp ?? state.lastAccepted;
    if (timestampAnchor !== undefined) {
      const timestampDelta = timestampDistance(
        current.identity.rtpTimestamp,
        timestampAnchor.identity.rtpTimestamp,
      );
      if (timestampDelta < -current.sampleRate && localGap >= 0) {
        reasons.add("timestamp-reset");
      }
    }
    return [...reasons];
  }

  private reconnectGap(
    state: StreamState,
    current: TrackedPacket,
  ): GapEvidence | undefined {
    const anchor = state.highestSequence ?? state.lastAccepted;
    if (anchor === undefined) {
      return undefined;
    }
    const sequenceDelta = sequenceDistance(
      current.identity.sequenceNumber,
      anchor.identity.sequenceNumber,
    );
    const localGap =
      current.identity.localStartSample -
      (state.localHighWaterEnd ?? anchor.identity.localEndSample);
    const timestampAnchor = state.highestTimestamp ?? state.lastAccepted;
    const timestampGap =
      timestampAnchor === undefined
        ? undefined
        : timestampDistance(
            current.identity.rtpTimestamp,
            timestampAnchor.identity.rtpTimestamp,
          );
    const previousArrival = state.lastAccepted?.arrivalTimeMs;
    const currentArrival = current.arrivalTimeMs;
    const arrivalGap =
      previousArrival === undefined || currentArrival === undefined
        ? undefined
        : currentArrival - previousArrival;

    return gapEvidence({
      rtpPackets: sequenceDelta > 1 ? sequenceDelta - 1 : 0,
      ...(timestampGap === undefined
        ? {}
        : { rtpTimestampTicks: timestampGap }),
      localSamples: localGap,
      ...(arrivalGap === undefined ? {} : { arrivalMs: arrivalGap }),
    });
  }

  private isStale(state: StreamState, current: TrackedPacket): boolean {
    const last = state.lastAccepted;
    if (last === undefined) {
      return false;
    }
    const delta = sequenceDistance(
      current.identity.sequenceNumber,
      last.identity.sequenceNumber,
    );
    if (delta >= -this.options.reorderWindow) {
      return false;
    }
    return !state.pendingMissing.has(current.identity.sequenceNumber);
  }

  private recordAcceptedContinuity(
    state: StreamState,
    current: TrackedPacket,
    overlaps: readonly TrackedPacket[],
    eventIds: number[],
  ): void {
    if (state.epoch === 0 && state.lastAccepted === undefined) {
      eventIds.push(
        this.ledger.append({
          kind: "stream-start",
          ssrc: current.identity.ssrc,
          epoch: state.epoch,
          packet: current.identity,
        }).id,
      );
    }

    const highest = state.highestSequence;
    const sequence = current.identity.sequenceNumber;
    const fillsKnownGap = state.pendingMissing.delete(sequence);
    if (fillsKnownGap) {
      eventIds.push(
        this.ledger.append({
          kind: "gap-filled",
          ssrc: current.identity.ssrc,
          epoch: state.epoch,
          packet: current.identity,
          ...(highest === undefined ? {} : { previous: highest.identity }),
          gap: gapEvidence({
            ...(highest === undefined
              ? {}
              : {
                  rtpPackets: Math.abs(
                    sequenceDistance(sequence, highest.identity.sequenceNumber),
                  ),
                }),
          }),
          detail: "late RTP packet filled a previously observed sequence gap",
        }).id,
      );
    } else if (highest !== undefined) {
      const sequenceDelta = sequenceDistance(
        sequence,
        highest.identity.sequenceNumber,
      );
      if (sequenceDelta > 1) {
        const missing = sequenceDelta - 1;
        this.rememberMissing(
          state,
          nextSequence(highest.identity.sequenceNumber),
          missing,
        );
        eventIds.push(
          this.ledger.append({
            kind: "sequence-gap",
            ssrc: current.identity.ssrc,
            epoch: state.epoch,
            packet: current.identity,
            previous: highest.identity,
            gap: gapEvidence({ rtpPackets: missing }),
            detail: `${missing} RTP sequence number(s) not yet observed`,
          }).id,
        );
      } else if (sequenceDelta < 0) {
        eventIds.push(
          this.ledger.append({
            kind: "reordered-packet",
            ssrc: current.identity.ssrc,
            epoch: state.epoch,
            packet: current.identity,
            previous: highest.identity,
            gap: gapEvidence({
              rtpPackets: Math.abs(sequenceDelta),
            }),
            detail: "packet arrived behind the sequence high-water mark",
          }).id,
        );
      }
    }

    if (
      state.localHighWaterEnd !== undefined &&
      current.identity.localStartSample > state.localHighWaterEnd
    ) {
      const localGap =
        current.identity.localStartSample - state.localHighWaterEnd;
      eventIds.push(
        this.ledger.append({
          kind: "local-sample-gap",
          ssrc: current.identity.ssrc,
          epoch: state.epoch,
          packet: current.identity,
          gap: gapEvidence({ localSamples: localGap }),
          detail: `${localGap} local sample(s) are not covered`,
        }).id,
      );
    }

    const timestampAnchor = state.highestTimestamp;
    if (timestampAnchor !== undefined) {
      const timestampDelta = timestampDistance(
        current.identity.rtpTimestamp,
        timestampAnchor.identity.rtpTimestamp,
      );
      const warningTicks = Math.max(
        current.sampleRate,
        timestampAnchor.sampleCount * 4,
      );
      if (
        timestampDelta < 0 ||
        timestampDelta - timestampAnchor.sampleCount > warningTicks
      ) {
        eventIds.push(
          this.ledger.append({
            kind: "timestamp-discontinuity",
            ssrc: current.identity.ssrc,
            epoch: state.epoch,
            packet: current.identity,
            previous: timestampAnchor.identity,
            gap: gapEvidence({
              rtpTimestampTicks: timestampDelta,
            }),
            detail: "RTP timestamp is not contiguous with the high-water mark",
          }).id,
        );
      }
    }

    if (overlaps.length > 0) {
      eventIds.push(
        this.ledger.append({
          kind: "placement-overlap",
          ssrc: current.identity.ssrc,
          epoch: state.epoch,
          packet: current.identity,
          ...(overlaps[0] === undefined
            ? {}
            : { previous: overlaps[0].identity }),
          gap: gapEvidence({
            localSamples: overlaps.reduce(
              (total, other) =>
                total +
                overlapSamples(
                  current.identity.localStartSample,
                  current.identity.localEndSample,
                  other.identity.localStartSample,
                  other.identity.localEndSample,
                ),
              0,
            ),
          }),
          detail:
            "local placement overlaps an accepted interval below the duplicate ratio",
        }).id,
      );
    }
  }

  private rememberMissing(
    state: StreamState,
    firstSequence: number,
    count: number,
  ): void {
    const limit = Math.min(count, this.options.maxPacketHistory * 2);
    for (let index = 0; index < limit; index += 1) {
      state.pendingMissing.add(toUint16(firstSequence + index));
    }
  }

  private rejectDuplicate(
    state: StreamState,
    eventEpoch: number,
    current: TrackedPacket,
    previous: TrackedPacket,
    disposition: DedupeDisposition,
    detail: string,
    priorEventIds: readonly number[] = [],
  ): DedupeResult {
    this.duplicatesSuppressed += 1;
    const eventIds = [...priorEventIds];
    if (this.options.recordDuplicates) {
      const event = this.ledger.append({
        kind: "duplicate-suppressed",
        ssrc: current.identity.ssrc,
        epoch: eventEpoch,
        packet: current.identity,
        previous: previous.identity,
        gap: gapEvidence({
          localSamples:
            current.identity.localStartSample -
            previous.identity.localStartSample,
          rtpTimestampTicks: timestampDistance(
            current.identity.rtpTimestamp,
            previous.identity.rtpTimestamp,
          ),
        }),
        disposition,
        detail,
      });
      eventIds.push(event.id);
    }
    return { accepted: false, disposition, eventIds };
  }
}

function isPlacementDuplicate(
  current: TrackedPacket,
  previous: TrackedPacket,
  options: ResolvedOptions,
): boolean {
  const overlap = overlapSamples(
    current.identity.localStartSample,
    current.identity.localEndSample,
    previous.identity.localStartSample,
    previous.identity.localEndSample,
  );
  if (overlap <= options.placementOverlapToleranceSamples) {
    return false;
  }
  const shorter = Math.min(
    current.identity.localEndSample - current.identity.localStartSample,
    previous.identity.localEndSample - previous.identity.localStartSample,
  );
  return overlap / shorter >= options.placementOverlapRatio;
}

function gapEvidence(fields: {
  readonly rtpPackets?: number;
  readonly rtpTimestampTicks?: number;
  readonly localSamples?: number;
  readonly arrivalMs?: number;
}): GapEvidence {
  return {
    ...(fields.rtpPackets === undefined
      ? {}
      : { rtpPackets: fields.rtpPackets }),
    ...(fields.rtpTimestampTicks === undefined
      ? {}
      : { rtpTimestampTicks: fields.rtpTimestampTicks }),
    ...(fields.localSamples === undefined
      ? {}
      : { localSamples: fields.localSamples }),
    ...(fields.arrivalMs === undefined
      ? {}
      : { arrivalMs: fields.arrivalMs }),
  };
}

function resolveOptions(options: DeduplicatorOptions): ResolvedOptions {
  const resolved: ResolvedOptions = {
    reorderWindow: options.reorderWindow ?? DEFAULTS.reorderWindow,
    disconnectAfterMissingPackets:
      options.disconnectAfterMissingPackets ??
      DEFAULTS.disconnectAfterMissingPackets,
    disconnectAfterLocalGapMs:
      options.disconnectAfterLocalGapMs ?? DEFAULTS.disconnectAfterLocalGapMs,
    disconnectAfterArrivalMs:
      options.disconnectAfterArrivalMs ?? DEFAULTS.disconnectAfterArrivalMs,
    placementOverlapToleranceSamples:
      options.placementOverlapToleranceSamples ??
      DEFAULTS.placementOverlapToleranceSamples,
    placementOverlapRatio:
      options.placementOverlapRatio ?? DEFAULTS.placementOverlapRatio,
    maxPacketHistory:
      options.maxPacketHistory ?? DEFAULTS.maxPacketHistory,
    maxEvidenceRecords:
      options.maxEvidenceRecords ?? DEFAULTS.maxEvidenceRecords,
    recordDuplicates:
      options.recordDuplicates ?? DEFAULTS.recordDuplicates,
  };

  assertPositiveInteger("reorderWindow", resolved.reorderWindow);
  assertPositiveInteger(
    "disconnectAfterMissingPackets",
    resolved.disconnectAfterMissingPackets,
  );
  assertPositiveNumber(
    "disconnectAfterLocalGapMs",
    resolved.disconnectAfterLocalGapMs,
  );
  assertPositiveNumber(
    "disconnectAfterArrivalMs",
    resolved.disconnectAfterArrivalMs,
  );
  assertNonNegativeInteger(
    "placementOverlapToleranceSamples",
    resolved.placementOverlapToleranceSamples,
  );
  if (
    !Number.isFinite(resolved.placementOverlapRatio) ||
    resolved.placementOverlapRatio <= 0 ||
    resolved.placementOverlapRatio > 1
  ) {
    throw new RangeError("placementOverlapRatio must be in (0, 1]");
  }
  assertPositiveInteger("maxPacketHistory", resolved.maxPacketHistory);
  if (
    resolved.maxEvidenceRecords !== Number.POSITIVE_INFINITY &&
    (!Number.isInteger(resolved.maxEvidenceRecords) ||
      resolved.maxEvidenceRecords < 1)
  ) {
    throw new RangeError("maxEvidenceRecords must be a positive integer");
  }
  return resolved;
}

function validatePacket(packet: MixedAudioPacket): string | undefined {
  if (!isUint32(packet.ssrc)) {
    return "ssrc must be an unsigned 32-bit integer";
  }
  if (!isUint16(packet.sequenceNumber)) {
    return "sequenceNumber must be an unsigned 16-bit integer";
  }
  if (!isUint32(packet.rtpTimestamp)) {
    return "rtpTimestamp must be an unsigned 32-bit integer";
  }
  if (
    !Number.isSafeInteger(packet.localStartSample) ||
    packet.localStartSample < 0
  ) {
    return "localStartSample must be a non-negative safe integer";
  }
  if (
    !Number.isFinite(packet.sampleRate) ||
    packet.sampleRate <= 0
  ) {
    return "sampleRate must be positive";
  }
  if (!(packet.samples instanceof Float32Array) || packet.samples.length === 0) {
    return "samples must be a non-empty Float32Array";
  }
  return undefined;
}

function assertPositiveInteger(name: string, value: number): void {
  if (!Number.isInteger(value) || value < 1) {
    throw new RangeError(`${name} must be a positive integer`);
  }
}

function assertPositiveNumber(name: string, value: number): void {
  if (!Number.isFinite(value) || value <= 0) {
    throw new RangeError(`${name} must be positive`);
  }
}

function assertNonNegativeInteger(name: string, value: number): void {
  if (!Number.isInteger(value) || value < 0) {
    throw new RangeError(`${name} must be a non-negative integer`);
  }
}
