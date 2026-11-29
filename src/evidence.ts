import type {
  ContinuityEvent,
  ContinuityEventKind,
  ContinuitySummary,
  DedupeDisposition,
  DisconnectReason,
  EvidenceExport,
  GapEvidence,
  PacketIdentity,
} from "./types.js";

export interface EvidenceInput {
  readonly kind: ContinuityEventKind;
  readonly ssrc: number;
  readonly epoch: number;
  readonly packet: PacketIdentity;
  readonly previous?: PacketIdentity;
  readonly gap?: GapEvidence;
  readonly reasons?: readonly DisconnectReason[];
  readonly disposition?: DedupeDisposition;
  readonly detail?: string;
}

/**
 * Append-only continuity audit trail. Reconnect processing never clears this
 * ledger, so evidence from before and after a transport reset remains paired.
 */
export class ContinuityLedger {
  private readonly records: ContinuityEvent[] = [];
  private nextId = 1;
  private dropped = 0;
  private reconnectCount = 0;
  private gapCount = 0;
  private localGapCount = 0;
  private duplicateCount = 0;

  public constructor(private readonly capacity = Number.POSITIVE_INFINITY) {
    if (
      capacity !== Number.POSITIVE_INFINITY &&
      (!Number.isInteger(capacity) || capacity < 1)
    ) {
      throw new RangeError("evidence capacity must be a positive integer");
    }
  }

  public append(input: EvidenceInput): ContinuityEvent {
    const previous = input.previous;
    const gap = input.gap;
    const reasons = input.reasons;
    const disposition = input.disposition;
    const detail = input.detail;

    const event: ContinuityEvent = {
      id: this.nextId++,
      kind: input.kind,
      ssrc: input.ssrc,
      epoch: input.epoch,
      localSample: input.packet.localStartSample,
      packet: input.packet,
      ...(previous === undefined ? {} : { previous }),
      ...(gap === undefined ? {} : { gap }),
      ...(reasons === undefined ? {} : { reasons }),
      ...(disposition === undefined ? {} : { disposition }),
      ...(detail === undefined ? {} : { detail }),
    };

    this.records.push(event);
    this.updateCounters(event);
    if (this.records.length > this.capacity) {
      this.records.shift();
      this.dropped += 1;
    }
    return event;
  }

  public all(): readonly ContinuityEvent[] {
    return this.records;
  }

  public summary(): ContinuitySummary {
    return {
      events: this.records.length,
      reconnects: this.reconnectCount,
      sequenceGaps: this.gapCount,
      localGaps: this.localGapCount,
      duplicatesSuppressed: this.duplicateCount,
      droppedEvidenceEvents: this.dropped,
    };
  }

  public export(): EvidenceExport {
    return {
      version: 1,
      summary: this.summary(),
      events: this.records.map((event) => structuredClone(event)),
    };
  }

  private updateCounters(event: ContinuityEvent): void {
    if (event.kind === "reconnected") {
      this.reconnectCount += 1;
    } else if (event.kind === "sequence-gap") {
      this.gapCount += 1;
    } else if (event.kind === "local-sample-gap") {
      this.localGapCount += 1;
    } else if (event.kind === "duplicate-suppressed") {
      this.duplicateCount += 1;
    }
  }
}
