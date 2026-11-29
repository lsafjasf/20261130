export const Phase = Object.freeze({
  CONNECTING: "connecting",
  LIVE: "live",
  REFRESHING: "refreshing",
  ROUTE_TIMEOUT: "route-timeout",
  OFFLINE: "offline",
  RECOVERING: "recovering",
});

export const RouteState = Object.freeze({
  UNKNOWN: "unknown",
  OK: "ok",
  OFFLINE: "offline",
  TIMEOUT: "timeout",
});

export const DEFAULT_TIMING = Object.freeze({
  shortGapMs: 1_000,
  liveStableMs: 500,
  offlineConfirmations: 2,
  offlineEnterMs: 2_500,
  routeTimeoutConfirmations: 2,
  recoveryFrames: 2,
  recoveryStableMs: 1_500,
});

const REASON = Object.freeze({
  FIRST_FRAME: "awaiting-first-frame",
  STREAMING: "streaming",
  FRAME_GAP: "frame-gap",
  ROUTE_TIMEOUT: "route-query-timeout",
  SOURCE_OFFLINE: "source-offline",
  VERIFYING: "verifying-recovery",
});

function assertTimestamp(value, name) {
  if (!Number.isFinite(value)) {
    throw new TypeError(`${name} must be a finite timestamp`);
  }
}

export class InputHealth {
  constructor({
    id = "input",
    now = () => Date.now(),
    timing = {},
    onTransition = () => {},
  } = {}) {
    this.id = id;
    this.now = now;
    this.timing = { ...DEFAULT_TIMING, ...timing };
    this.onTransition = onTransition;

    this.phase = Phase.CONNECTING;
    this.reason = REASON.FIRST_FRAME;
    this.changedAt = now();

    this.routeState = RouteState.UNKNOWN;
    this.lastRouteAt = null;
    this.lastRouteOkAt = null;
    this.consecutiveRouteTimeouts = 0;

    this.lastFrameAt = null;
    this.lastFrameSequence = null;
    this.frameCount = 0;
    this.liveCandidateAt = null;

    this.offlineEvidenceSince = null;
    this.offlineConfirmations = 0;

    this.recoveryStartedAt = null;
    this.recoveryFrameCount = 0;
    this.recoverySessionId = null;
    this.activeSessionId = null;
  }

  recordFrame({ sequence = null, at = this.now() } = {}) {
    assertTimestamp(at, "frame timestamp");
    if (
      this.phase === Phase.OFFLINE &&
      this.routeState !== RouteState.OK
    ) {
      return false;
    }
    if (this.lastFrameAt !== null && at < this.lastFrameAt) {
      return false;
    }
    if (
      sequence !== null &&
      this.lastFrameSequence !== null &&
      sequence <= this.lastFrameSequence
    ) {
      return false;
    }

    const previousFrameAt = this.lastFrameAt;
    this.lastFrameAt = at;
    if (sequence !== null) {
      this.lastFrameSequence = sequence;
    }
    this.frameCount += 1;

    if (this.routeState === RouteState.OFFLINE) {
      this.offlineEvidenceSince = null;
      this.offlineConfirmations = 0;
    }

    if (this.phase === Phase.RECOVERING) {
      this.recoveryFrameCount += 1;
    } else if (
      this.routeState === RouteState.OK &&
      this.phase !== Phase.LIVE
    ) {
      const wasShortGap =
        previousFrameAt !== null &&
        at - previousFrameAt <= this.timing.shortGapMs;
      if (!wasShortGap || this.liveCandidateAt === null) {
        this.liveCandidateAt = at + this.timing.liveStableMs;
      }
    }

    this.evaluate(at);
    return true;
  }

  routeOnline({ sessionId = null, at = this.now() } = {}) {
    assertTimestamp(at, "route timestamp");
    const sessionChanged =
      sessionId !== null &&
      this.activeSessionId !== null &&
      sessionId !== this.activeSessionId;
    this.routeState = RouteState.OK;
    this.lastRouteAt = at;
    this.lastRouteOkAt = at;
    this.consecutiveRouteTimeouts = 0;
    this.offlineEvidenceSince = null;
    this.offlineConfirmations = 0;
    this.activeSessionId = sessionId ?? this.activeSessionId;
    if (sessionChanged) {
      this.lastFrameSequence = null;
    }

    if (this.phase === Phase.OFFLINE && this.recoveryStartedAt === null) {
      this.recoveryStartedAt = at;
      this.recoveryFrameCount = 0;
      this.recoverySessionId = sessionId;
      this.liveCandidateAt = null;
      this.transition(Phase.RECOVERING, REASON.VERIFYING, at);
    } else if (this.phase === Phase.OFFLINE) {
      this.transition(Phase.RECOVERING, REASON.VERIFYING, at);
    }

    this.evaluate(at);
    return this.snapshot(at);
  }

  beginRecovery({ sessionId = null, at = this.now(), force = false } = {}) {
    assertTimestamp(at, "recovery timestamp");
    if (!force && this.phase !== Phase.OFFLINE) {
      return this.snapshot(at);
    }
    this.recoveryStartedAt = at;
    this.recoveryFrameCount = 0;
    this.recoverySessionId = sessionId;
    this.activeSessionId = sessionId ?? this.activeSessionId;
    this.lastFrameSequence = null;
    this.liveCandidateAt = null;
    this.transition(Phase.RECOVERING, REASON.VERIFYING, at);
    return this.snapshot(at);
  }

  routeOffline({ at = this.now() } = {}) {
    assertTimestamp(at, "route timestamp");
    this.routeState = RouteState.OFFLINE;
    this.lastRouteAt = at;
    this.consecutiveRouteTimeouts = 0;
    if (this.offlineEvidenceSince === null) {
      this.offlineEvidenceSince = at;
    }
    this.offlineConfirmations += 1;
    this.liveCandidateAt = null;

    this.evaluate(at);
    return this.snapshot(at);
  }

  routeTimeout({ at = this.now() } = {}) {
    assertTimestamp(at, "route timestamp");
    this.lastRouteAt = at;
    this.consecutiveRouteTimeouts += 1;
    if (
      this.consecutiveRouteTimeouts >=
      this.timing.routeTimeoutConfirmations
    ) {
      this.routeState = RouteState.TIMEOUT;
    }

    this.evaluate(at);
    return this.snapshot(at);
  }

  tick(at = this.now()) {
    assertTimestamp(at, "tick timestamp");
    this.evaluate(at);
    return this.snapshot(at);
  }

  evaluate(at) {
    if (this.shouldConfirmOffline(at)) {
      this.liveCandidateAt = null;
      this.recoveryStartedAt = null;
      this.recoveryFrameCount = 0;
      this.transition(Phase.OFFLINE, REASON.SOURCE_OFFLINE, at);
      return;
    }

    if (this.phase === Phase.OFFLINE) {
      return;
    }

    const frameAge =
      this.lastFrameAt === null ? Infinity : at - this.lastFrameAt;
    const frameIsFresh = frameAge <= this.timing.shortGapMs;

    if (this.phase === Phase.RECOVERING) {
      if (this.routeState === RouteState.OFFLINE) {
        return;
      }
      const routeIsHealthy = this.routeState === RouteState.OK;
      const enoughFrames =
        this.recoveryFrameCount >= this.timing.recoveryFrames;
      const heldLongEnough =
        this.recoveryStartedAt !== null &&
        at - this.recoveryStartedAt >= this.timing.recoveryStableMs;
      if (routeIsHealthy && enoughFrames && heldLongEnough && frameIsFresh) {
        this.transition(Phase.LIVE, REASON.STREAMING, at);
      }
      return;
    }

    if (frameIsFresh) {
      if (this.phase === Phase.LIVE) {
        return;
      }
      const candidateReady =
        this.liveCandidateAt !== null && at >= this.liveCandidateAt;
      if (
        candidateReady &&
        (this.routeState === RouteState.OK ||
          this.routeState === RouteState.TIMEOUT)
      ) {
        this.liveCandidateAt = null;
        this.transition(Phase.LIVE, REASON.STREAMING, at);
      } else if (
        this.phase !== Phase.CONNECTING &&
        this.phase !== Phase.REFRESHING &&
        this.phase !== Phase.ROUTE_TIMEOUT
      ) {
        this.transition(Phase.REFRESHING, REASON.FRAME_GAP, at);
      }
      return;
    }

    this.liveCandidateAt = null;
    if (this.routeState === RouteState.OFFLINE) {
      this.transition(Phase.REFRESHING, REASON.FRAME_GAP, at);
      return;
    }
    if (this.routeState === RouteState.TIMEOUT) {
      this.transition(Phase.ROUTE_TIMEOUT, REASON.ROUTE_TIMEOUT, at);
      return;
    }
    if (frameAge === Infinity) {
      this.transition(Phase.CONNECTING, REASON.FIRST_FRAME, at);
      return;
    }
    this.transition(Phase.REFRESHING, REASON.FRAME_GAP, at);
  }

  shouldConfirmOffline(at) {
    const noFreshFrames =
      this.lastFrameAt === null ||
      at - this.lastFrameAt > this.timing.shortGapMs;
    return (
      this.routeState === RouteState.OFFLINE &&
      noFreshFrames &&
      this.offlineConfirmations >= this.timing.offlineConfirmations &&
      this.offlineEvidenceSince !== null &&
      at - this.offlineEvidenceSince >= this.timing.offlineEnterMs
    );
  }

  transition(phase, reason, at) {
    if (phase === this.phase && reason === this.reason) {
      return;
    }
    const previousPhase = this.phase;
    this.phase = phase;
    this.reason = reason;
    this.changedAt = at;
    this.onTransition({
      id: this.id,
      previousPhase,
      phase,
      reason,
      at,
      snapshot: this.snapshot(at),
    });
  }

  snapshot(at = this.now()) {
    const frameGapMs =
      this.lastFrameAt === null ? null : Math.max(0, at - this.lastFrameAt);
    return {
      id: this.id,
      phase: this.phase,
      reason: this.reason,
      changedAt: this.changedAt,
      routeState: this.routeState,
      lastRouteAt: this.lastRouteAt,
      lastRouteOkAt: this.lastRouteOkAt,
      consecutiveRouteTimeouts: this.consecutiveRouteTimeouts,
      lastFrameAt: this.lastFrameAt,
      lastFrameSequence: this.lastFrameSequence,
      frameGapMs,
      frameCount: this.frameCount,
      offlineConfirmations: this.offlineConfirmations,
      offlineEvidenceSince: this.offlineEvidenceSince,
      recoveryStartedAt: this.recoveryStartedAt,
      recoveryFrameCount: this.recoveryFrameCount,
      recoverySessionId: this.recoverySessionId,
    };
  }
}
