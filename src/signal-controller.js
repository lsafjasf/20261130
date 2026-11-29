import { FrameGate } from "./frame-gate.js";
import { InputHealth, Phase } from "./input-health.js";

export class InputSignalController {
  constructor({
    id,
    route,
    now = () => Date.now(),
    timing = {},
    routeTimeoutMs = 1_200,
    onChange = () => {},
    onFrame = () => {},
    onReject = () => {},
  }) {
    if (typeof route !== "function") {
      throw new TypeError("route must be a function");
    }

    this.id = id;
    this.route = route;
    this.now = now;
    this.routeTimeoutMs = routeTimeoutMs;
    this.onChange = onChange;
    this.onFrame = onFrame;
    this.onReject = onReject;
    this.queryGeneration = 0;
    this.routePending = false;
    this.sessionId = null;
    this.lastRejection = null;

    this.gate = new FrameGate({
      onReject: (event) => {
        this.lastRejection = event;
        this.onReject(event);
      },
    });
    this.health = new InputHealth({
      id,
      now,
      timing,
      onTransition: () => this.emit(),
    });
  }

  async checkRoute() {
    if (this.routePending) {
      return this.snapshot();
    }

    this.routePending = true;
    const generation = ++this.queryGeneration;
    const startedAt = this.now();
    let timer;

    try {
      const timeout = new Promise((resolve) => {
        timer = setTimeout(
          () => resolve({ status: "timeout", timedOut: true }),
          this.routeTimeoutMs,
        );
      });
      const result = await Promise.race([
        Promise.resolve().then(() => this.route()),
        timeout,
      ]);
      clearTimeout(timer);

      if (generation !== this.queryGeneration) {
        return this.snapshot();
      }
      this.applyRoute(result, this.now(), startedAt);
    } catch {
      if (generation === this.queryGeneration) {
        this.applyRoute({ status: "timeout" }, this.now(), startedAt);
      }
    } finally {
      clearTimeout(timer);
      if (generation === this.queryGeneration) {
        this.routePending = false;
      }
    }

    return this.snapshot();
  }

  applyRoute(result, at = this.now(), startedAt = at) {
    const status = result?.status ?? "timeout";
    const previousSessionId = this.sessionId;

    if (status === "online") {
      const sessionChanged =
        previousSessionId !== null &&
        result.sessionId != null &&
        result.sessionId !== previousSessionId;
      const reopening =
        !this.gate.open ||
        this.health.phase === Phase.OFFLINE ||
        this.health.phase === Phase.RECOVERING ||
        sessionChanged;

      if (reopening) {
        this.gate.arm({
          sessionId: result.sessionId ?? null,
          floorSequence: result.headSequence,
          at: startedAt,
        });
      }
      this.sessionId = result.sessionId ?? this.sessionId;
      this.health.routeOnline({ sessionId: this.sessionId, at });
      if (sessionChanged && this.health.phase !== Phase.RECOVERING) {
        this.health.beginRecovery({
          sessionId: this.sessionId,
          at,
          force: true,
        });
      }
    } else if (status === "offline") {
      this.health.routeOffline({ at });
    } else {
      this.health.routeTimeout({ at });
    }

    this.syncGate();
    this.emit();
    return this.snapshot();
  }

  receiveFrame(frame) {
    const receivedAt = Number.isFinite(frame?.receivedAt)
      ? frame.receivedAt
      : this.now();
    const candidate = { ...frame, receivedAt };
    if (!this.gate.accept(candidate)) {
      return false;
    }

    const accepted = this.health.recordFrame({
      sequence: candidate.sequence,
      at: receivedAt,
    });
    if (!accepted) {
      this.lastRejection = { reason: "health-rejected", frame: candidate };
      this.onReject(this.lastRejection);
      this.emit();
      return false;
    }
    this.lastRejection = null;
    this.syncGate();
    this.onFrame(candidate);
    this.emit();
    return true;
  }

  tick(at = this.now()) {
    this.health.tick(at);
    this.syncGate();
    this.emit();
    return this.snapshot(at);
  }

  syncGate() {
    if (this.health.phase === Phase.OFFLINE && this.gate.open) {
      this.gate.close();
    }
  }

  snapshot(at = this.now()) {
    return {
      ...this.health.snapshot(at),
      sessionId: this.sessionId,
      routePending: this.routePending,
      gate: this.gate.snapshot(),
      lastRejection: this.lastRejection,
    };
  }

  emit() {
    this.onChange(this.snapshot());
  }
}
