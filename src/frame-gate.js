export const GateRejection = Object.freeze({
  CLOSED: "gate-closed",
  SESSION: "stale-session",
  SEQUENCE: "stale-sequence",
  ARRIVAL: "stale-arrival",
  INVALID: "invalid-frame",
});

export class FrameGate {
  constructor({ onReject = () => {} } = {}) {
    this.onReject = onReject;
    this.open = false;
    this.sessionId = null;
    this.floorSequence = -1;
    this.acceptAfter = -Infinity;
    this.lastAcceptedSequence = null;
  }

  arm({
    sessionId = null,
    floorSequence = -1,
    at = Date.now(),
    requireSession = sessionId !== null,
  } = {}) {
    this.open = true;
    this.sessionId = sessionId;
    this.floorSequence = Number.isFinite(floorSequence)
      ? floorSequence
      : -1;
    this.acceptAfter = Number.isFinite(at) ? at : Date.now();
    this.lastAcceptedSequence = null;
    this.requireSession = requireSession;
  }

  close() {
    this.open = false;
    this.sessionId = null;
    this.floorSequence = -1;
    this.acceptAfter = Infinity;
    this.lastAcceptedSequence = null;
  }

  accept(frame) {
    if (!frame || !Number.isFinite(frame.sequence)) {
      return this.reject(GateRejection.INVALID, frame);
    }
    if (!this.open) {
      return this.reject(GateRejection.CLOSED, frame);
    }
    if (
      this.requireSession &&
      this.sessionId !== null &&
      frame.sessionId !== this.sessionId
    ) {
      return this.reject(GateRejection.SESSION, frame);
    }
    if (frame.sequence <= this.floorSequence) {
      return this.reject(GateRejection.SEQUENCE, frame);
    }
    if (
      Number.isFinite(frame.receivedAt) &&
      frame.receivedAt < this.acceptAfter
    ) {
      return this.reject(GateRejection.ARRIVAL, frame);
    }

    this.floorSequence = frame.sequence;
    this.lastAcceptedSequence = frame.sequence;
    return true;
  }

  reject(reason, frame) {
    this.onReject({
      reason,
      frame,
      sessionId: this.sessionId,
      floorSequence: this.floorSequence,
    });
    return false;
  }

  snapshot() {
    return {
      open: this.open,
      sessionId: this.sessionId,
      floorSequence: this.floorSequence,
      acceptAfter: this.acceptAfter,
      lastAcceptedSequence: this.lastAcceptedSequence,
    };
  }
}
