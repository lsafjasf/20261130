export interface MixedAudioPacket {
  /** RTP synchronization source. */
  readonly ssrc: number;
  /** Unsigned 16-bit RTP sequence number. */
  readonly sequenceNumber: number;
  /** Unsigned 32-bit RTP timestamp in sample-rate ticks. */
  readonly rtpTimestamp: number;
  /** First output sample occupied by this packet on the local mixer timeline. */
  readonly localStartSample: number;
  /** PCM frames in source order. One element is one mono sample/frame. */
  readonly samples: Float32Array;
  /** Frames per second represented by rtpTimestamp and localStartSample. */
  readonly sampleRate: number;
  /** Optional receive time, used only as an additional disconnect signal. */
  readonly arrivalTimeMs?: number;
}

export interface DeduplicatorOptions {
  /** Negative RTP sequence jumps larger than this are not treated as reordering. */
  readonly reorderWindow?: number;
  /** Missing packets at or above this count are classified as a reconnection. */
  readonly disconnectAfterMissingPackets?: number;
  /** A local sample gap at or above this duration is classified as a reconnection. */
  readonly disconnectAfterLocalGapMs?: number;
  /** Arrival gap used as a reconnection signal when arrivalTimeMs is supplied. */
  readonly disconnectAfterArrivalMs?: number;
  /** Overlap larger than this is a local placement collision. */
  readonly placementOverlapToleranceSamples?: number;
  /** Fraction of the shorter interval that must overlap to be a duplicate. */
  readonly placementOverlapRatio?: number;
  /** Bounds per-stream metadata memory; evidence is not bounded by this option. */
  readonly maxPacketHistory?: number;
  /** Bounds the in-memory evidence ledger, with an explicit overflow record. */
  readonly maxEvidenceRecords?: number;
  /** Record suppressed duplicates in the continuity ledger. */
  readonly recordDuplicates?: boolean;
}

export type DedupeDisposition =
  | "accepted"
  | "duplicate-rtp-sequence"
  | "duplicate-source-timestamp"
  | "duplicate-local-position"
  | "stale-sequence"
  | "invalid-packet";

export type DisconnectReason =
  | "sequence-reset"
  | "local-gap"
  | "arrival-gap"
  | "sample-rate-change"
  | "timestamp-reset";

export interface PacketIdentity {
  readonly ssrc: number;
  readonly sequenceNumber: number;
  readonly rtpTimestamp: number;
  readonly localStartSample: number;
  readonly localEndSample: number;
}

export interface GapEvidence {
  readonly rtpPackets?: number;
  readonly rtpTimestampTicks?: number;
  readonly localSamples?: number;
  readonly arrivalMs?: number;
}

export type ContinuityEventKind =
  | "stream-start"
  | "sequence-gap"
  | "local-sample-gap"
  | "timestamp-discontinuity"
  | "reordered-packet"
  | "gap-filled"
  | "reconnected"
  | "duplicate-suppressed"
  | "stale-packet"
  | "placement-overlap";

export interface ContinuityEvent {
  readonly id: number;
  readonly kind: ContinuityEventKind;
  readonly ssrc: number;
  readonly epoch: number;
  readonly localSample: number;
  readonly packet: PacketIdentity;
  readonly previous?: PacketIdentity;
  readonly gap?: GapEvidence;
  readonly reasons?: readonly DisconnectReason[];
  readonly disposition?: DedupeDisposition;
  readonly detail?: string;
}

export interface ContinuitySummary {
  readonly events: number;
  readonly reconnects: number;
  readonly sequenceGaps: number;
  readonly localGaps: number;
  readonly duplicatesSuppressed: number;
  readonly droppedEvidenceEvents: number;
}

export interface EvidenceExport {
  readonly version: 1;
  readonly summary: ContinuitySummary;
  readonly events: readonly ContinuityEvent[];
}

export interface DedupeResult {
  readonly accepted: boolean;
  readonly disposition: DedupeDisposition;
  readonly eventIds: readonly number[];
  readonly packet?: MixedAudioPacket;
}

export interface DeduplicatorStats {
  readonly packetsSeen: number;
  readonly packetsAccepted: number;
  readonly duplicatesSuppressed: number;
  readonly reconnects: number;
  readonly evidenceEvents: number;
}
