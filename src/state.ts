import type {
  MixedAudioPacket,
  PacketIdentity,
} from "./types.js";

export interface TrackedPacket {
  readonly identity: PacketIdentity;
  readonly sampleRate: number;
  readonly sampleCount: number;
  readonly arrivalTimeMs?: number;
}

export interface ArchivedState {
  readonly epoch: number;
  readonly sampleRate: number;
  readonly sequenceIndex: ReadonlyMap<number, TrackedPacket>;
  readonly timestampIndex: ReadonlyMap<number, TrackedPacket>;
  readonly localHighWaterEnd: number | undefined;
}

export interface StreamState {
  readonly ssrc: number;
  epoch: number;
  sampleRate: number;
  lastAccepted: TrackedPacket | undefined;
  highestSequence: TrackedPacket | undefined;
  highestTimestamp: TrackedPacket | undefined;
  localHighWaterEnd: number | undefined;
  readonly sequenceIndex: Map<number, TrackedPacket>;
  readonly timestampIndex: Map<number, TrackedPacket>;
  readonly placements: TrackedPacket[];
  readonly pendingMissing: Set<number>;
  archive: ArchivedState | undefined;
  archiveAcceptedPackets: number;
}

export function packetIdentity(packet: MixedAudioPacket): PacketIdentity {
  return {
    ssrc: packet.ssrc,
    sequenceNumber: packet.sequenceNumber,
    rtpTimestamp: packet.rtpTimestamp,
    localStartSample: packet.localStartSample,
    localEndSample: packet.localStartSample + packet.samples.length,
  };
}

export function trackedPacket(packet: MixedAudioPacket): TrackedPacket {
  return {
    identity: packetIdentity(packet),
    sampleRate: packet.sampleRate,
    sampleCount: packet.samples.length,
    ...(packet.arrivalTimeMs === undefined
      ? {}
      : { arrivalTimeMs: packet.arrivalTimeMs }),
  };
}

export function createStreamState(
  ssrc: number,
  sampleRate: number,
): StreamState {
  return {
    ssrc,
    epoch: 0,
    sampleRate,
    lastAccepted: undefined,
    highestSequence: undefined,
    highestTimestamp: undefined,
    localHighWaterEnd: undefined,
    sequenceIndex: new Map(),
    timestampIndex: new Map(),
    placements: [],
    pendingMissing: new Set(),
    archive: undefined,
    archiveAcceptedPackets: 0,
  };
}

export function archiveCurrent(state: StreamState): void {
  state.archive = {
    epoch: state.epoch,
    sampleRate: state.sampleRate,
    sequenceIndex: new Map(state.sequenceIndex),
    timestampIndex: new Map(state.timestampIndex),
    localHighWaterEnd: state.localHighWaterEnd,
  };
}

export function advanceEpoch(state: StreamState, sampleRate: number): void {
  archiveCurrent(state);
  state.epoch += 1;
  state.sampleRate = sampleRate;
  state.lastAccepted = undefined;
  state.highestSequence = undefined;
  state.highestTimestamp = undefined;
  state.localHighWaterEnd = undefined;
  state.sequenceIndex.clear();
  state.timestampIndex.clear();
  state.placements.length = 0;
  state.pendingMissing.clear();
  state.archiveAcceptedPackets = 0;
}

export function recordAccepted(
  state: StreamState,
  tracked: TrackedPacket,
  maxHistory: number,
): void {
  state.lastAccepted = tracked;
  state.archiveAcceptedPackets += 1;
  state.sequenceIndex.set(tracked.identity.sequenceNumber, tracked);
  state.timestampIndex.set(tracked.identity.rtpTimestamp, tracked);
  insertPlacement(state.placements, tracked);

  if (
    state.highestSequence === undefined ||
    isNewerSequence(
      tracked.identity.sequenceNumber,
      state.highestSequence.identity.sequenceNumber,
    )
  ) {
    state.highestSequence = tracked;
  }
  if (
    state.highestTimestamp === undefined ||
    isNewerTimestamp(
      tracked.identity.rtpTimestamp,
      state.highestTimestamp.identity.rtpTimestamp,
    )
  ) {
    state.highestTimestamp = tracked;
  }
  state.localHighWaterEnd = Math.max(
    state.localHighWaterEnd ?? tracked.identity.localStartSample,
    tracked.identity.localEndSample,
  );
  trimHistory(state, maxHistory);
}

export function findPlacementOverlap(
  placements: readonly TrackedPacket[],
  start: number,
  end: number,
): readonly TrackedPacket[] {
  let low = 0;
  let high = placements.length;
  while (low < high) {
    const middle = (low + high) >>> 1;
    const candidate = placements[middle];
    if (candidate !== undefined && candidate.identity.localStartSample < start) {
      low = middle + 1;
    } else {
      high = middle;
    }
  }

  const overlaps: TrackedPacket[] = [];
  for (let index = Math.max(0, low - 1); index < placements.length; index += 1) {
    const candidate = placements[index];
    if (candidate === undefined) {
      break;
    }
    if (candidate.identity.localStartSample >= end) {
      break;
    }
    if (
      candidate.identity.localEndSample > start &&
      candidate.identity.localStartSample < end
    ) {
      overlaps.push(candidate);
    }
  }
  return overlaps;
}

export function overlapSamples(
  leftStart: number,
  leftEnd: number,
  rightStart: number,
  rightEnd: number,
): number {
  return Math.max(0, Math.min(leftEnd, rightEnd) - Math.max(leftStart, rightStart));
}

function insertPlacement(
  placements: TrackedPacket[],
  tracked: TrackedPacket,
): void {
  let low = 0;
  let high = placements.length;
  while (low < high) {
    const middle = (low + high) >>> 1;
    const candidate = placements[middle];
    if (
      candidate !== undefined &&
      candidate.identity.localStartSample <= tracked.identity.localStartSample
    ) {
      low = middle + 1;
    } else {
      high = middle;
    }
  }
  placements.splice(low, 0, tracked);
}

function trimHistory(state: StreamState, maxHistory: number): void {
  while (state.sequenceIndex.size > maxHistory) {
    const oldest = state.sequenceIndex.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    state.sequenceIndex.delete(oldest);
  }
  while (state.timestampIndex.size > maxHistory) {
    const oldest = state.timestampIndex.keys().next().value;
    if (oldest === undefined) {
      break;
    }
    state.timestampIndex.delete(oldest);
  }
  if (state.placements.length > maxHistory) {
    state.placements.splice(0, state.placements.length - maxHistory);
  }
  while (state.pendingMissing.size > maxHistory * 2) {
    const oldest = state.pendingMissing.values().next().value;
    if (oldest === undefined) {
      break;
    }
    state.pendingMissing.delete(oldest);
  }
}

function isNewerSequence(current: number, previous: number): boolean {
  const distance = ((((current - previous) & 0xffff) + 0x8000) & 0xffff) - 0x8000;
  return distance > 0;
}

function isNewerTimestamp(current: number, previous: number): boolean {
  return ((current - previous) | 0) > 0;
}
