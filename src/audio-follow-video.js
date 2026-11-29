const DEFAULT_CONFIG = Object.freeze({
  minVideoSegmentMs: 650,
  stabilitySettleMs: 100,
  audioCrossfadeMs: 240,
  manualCrossfadeMs: 0,
  dialogueThreshold: 0.5,
  defaultPriority: 0,
  gainCurve: "linear",
});

const ALIASES = new Map([
  ["video", "video-switch"],
  ["cut", "video-switch"],
  ["take", "video-switch"],
  ["vad", "dialogue"],
  ["dialogue-activity", "dialogue"],
  ["manual", "manual-override"],
  ["manual-release", "release-manual-override"],
  ["advance", "tick"],
  ["priority", "set-priority"],
]);

function finiteNumber(value, fallback, name) {
  if (value === undefined) return fallback;
  if (!Number.isFinite(value) || value < 0) {
    throw new RangeError(`${name} must be a finite number greater than or equal to 0`);
  }
  return value;
}

function sourceName(value, name) {
  if (typeof value !== "string" || value.trim() === "") {
    throw new TypeError(`${name} must be a non-empty string`);
  }
  return value;
}

function clamp(value, min, max) {
  return Math.min(max, Math.max(min, value));
}

function copy(value) {
  return value == null ? value : structuredClone(value);
}

export class AudioFollowVideoController {
  constructor(options = {}) {
    const suppliedConfig = options.config ?? {};
    this.config = {
      minVideoSegmentMs: finiteNumber(
        suppliedConfig.minVideoSegmentMs,
        DEFAULT_CONFIG.minVideoSegmentMs,
        "config.minVideoSegmentMs",
      ),
      stabilitySettleMs: finiteNumber(
        suppliedConfig.stabilitySettleMs,
        DEFAULT_CONFIG.stabilitySettleMs,
        "config.stabilitySettleMs",
      ),
      audioCrossfadeMs: finiteNumber(
        suppliedConfig.audioCrossfadeMs,
        DEFAULT_CONFIG.audioCrossfadeMs,
        "config.audioCrossfadeMs",
      ),
      manualCrossfadeMs: finiteNumber(
        suppliedConfig.manualCrossfadeMs,
        DEFAULT_CONFIG.manualCrossfadeMs,
        "config.manualCrossfadeMs",
      ),
      dialogueThreshold: clamp(
        finiteNumber(
          suppliedConfig.dialogueThreshold,
          DEFAULT_CONFIG.dialogueThreshold,
          "config.dialogueThreshold",
        ),
        0,
        1,
      ),
      defaultPriority: finiteNumber(
        suppliedConfig.defaultPriority,
        DEFAULT_CONFIG.defaultPriority,
        "config.defaultPriority",
      ),
      gainCurve:
        suppliedConfig.gainCurve === "equal-power" ? "equal-power" : "linear",
    };

    const initialVideo = sourceName(
      options.initialVideoSource ?? options.videoSource ?? "program",
      "initialVideoSource",
    );
    const initialAudio = sourceName(
      options.initialAudioSource ?? options.audioSource ?? initialVideo,
      "initialAudioSource",
    );
    const priorities = options.priorities ?? options.sourcePriority ?? {};

    this.priorities = new Map();
    for (const [source, priority] of Object.entries(priorities)) {
      this.priorities.set(
        sourceName(source, "priority source"),
        finiteNumber(priority, 0, `priority for ${source}`),
      );
    }

    this.nowMs = 0;
    this.video = {
      source: initialVideo,
      sinceMs: 0,
      transitionMs: 0,
      plannedDurationMs: null,
      audioCrossfadeMs: this.config.audioCrossfadeMs,
    };
    this.audio = { source: initialAudio, mode: "auto", sinceMs: 0 };
    this.dialogue = new Map();
    this.manualOverride = null;
    this.crossfade = null;
    this.pending = null;
    this.lastDecision = {
      action: "in-sync",
      reason: "initial-source",
      source: initialAudio,
    };
    this.revision = 0;
    this.listeners = new Set();
  }

  subscribe(listener) {
    if (typeof listener !== "function") {
      throw new TypeError("listener must be a function");
    }
    this.listeners.add(listener);
    return () => this.listeners.delete(listener);
  }

  process(event) {
    if (event == null || typeof event !== "object") {
      throw new TypeError("event must be an object");
    }
    const type = ALIASES.get(event.type) ?? event.type;
    switch (type) {
      case "video-switch":
        return this.videoSwitch(event.source, event);
      case "dialogue":
        return this.setDialogueActivity(event.source, event.active, event);
      case "manual-override":
        return this.setManualOverride(event.source, event);
      case "release-manual-override":
        return this.setManualOverride(null, event);
      case "tick":
        return this.tick(event.atMs ?? event.at);
      case "set-priority":
        return this.setSourcePriority(event.source, event.priority, event);
      default:
        throw new TypeError(`unsupported event type: ${String(event.type)}`);
    }
  }

  videoSwitch(source, options = {}) {
    const target = sourceName(source, "video source");
    const atMs = this._clock(options.atMs ?? options.at);
    const transitionMs = finiteNumber(
      options.transitionMs ?? options.transitionDurationMs,
      0,
      "transitionMs",
    );
    const plannedDurationMs =
      options.durationMs === undefined || options.durationMs === null
        ? null
        : finiteNumber(options.durationMs, null, "durationMs");
    const audioCrossfadeMs = finiteNumber(
      options.audioCrossfadeMs,
      this.config.audioCrossfadeMs,
      "audioCrossfadeMs",
    );

    this._clearCompletedCrossfade();
    if (target !== this.video.source) {
      this.video = {
        source: target,
        sinceMs: atMs,
        transitionMs,
        plannedDurationMs,
        audioCrossfadeMs,
      };
    }

    this._evaluate("video-switch");
    this.revision += 1;
    this._emit();
    return this.getState();
  }

  setDialogueActivity(source, active, optionsOrTime = {}) {
    const target = sourceName(source, "dialogue source");
    const options =
      typeof optionsOrTime === "number"
        ? { atMs: optionsOrTime }
        : (optionsOrTime ?? {});
    const atMs = this._clock(options.atMs ?? options.at);
    const confidence = clamp(
      finiteNumber(options.confidence, active === false ? 0 : 1, "confidence"),
      0,
      1,
    );
    const isActive =
      typeof active === "boolean"
        ? active
        : confidence >= this.config.dialogueThreshold;
    const previous = this.dialogue.get(target);

    this.dialogue.set(target, {
      active: isActive,
      confidence: isActive ? Math.max(confidence, this.config.dialogueThreshold) : confidence,
      sinceMs:
        previous?.active === isActive ? previous.sinceMs : atMs,
      updatedAtMs: atMs,
    });

    this._evaluate("dialogue-activity");
    this.revision += 1;
    this._emit();
    return this.getState();
  }

  setManualOverride(source, options = {}) {
    const atMs = this._clock(options.atMs ?? options.at);
    this._clearCompletedCrossfade();

    if (source === null || source === undefined) {
      this.manualOverride = null;
      this._evaluate("manual-release");
      this.revision += 1;
      this._emit();
      return this.getState();
    }

    const target = sourceName(source, "manual audio source");
    this.manualOverride = { source: target, sinceMs: atMs };
    this.pending = null;
    if (target !== this.audio.source) {
      this._commitAudio(target, atMs, "manual-override", true);
    } else {
      this.audio.mode = "manual";
    }

    this.lastDecision = {
      action: "manual",
      reason: "manual-override",
      source: target,
      videoSource: this.video.source,
      audioSource: this.audio.source,
    };
    this.revision += 1;
    this._emit();
    return this.getState();
  }

  releaseManualOverride(atMs) {
    return this.setManualOverride(null, { atMs });
  }

  tick(atMs) {
    this._clock(atMs);
    this._clearCompletedCrossfade();
    this._evaluate("tick");
    this.revision += 1;
    this._emit();
    return this.getState();
  }

  setSourcePriority(source, priority, optionsOrTime = {}) {
    const target = sourceName(source, "priority source");
    const options =
      typeof optionsOrTime === "number"
        ? { atMs: optionsOrTime }
        : (optionsOrTime ?? {});
    const atMs = this._clock(options.atMs ?? options.at);
    this.priorities.set(target, finiteNumber(priority, 0, "priority"));
    this._evaluate("priority-change");
    this.revision += 1;
    this._emit();
    return this.getState();
  }

  _clock(atMs) {
    if (atMs === undefined || atMs === null) return this.nowMs;
    if (!Number.isFinite(atMs) || atMs < this.nowMs) {
      throw new RangeError("event time must be finite and non-decreasing");
    }
    this.nowMs = atMs;
    return this.nowMs;
  }

  _dialogueActive(source) {
    return Boolean(this.dialogue.get(source)?.active);
  }

  _priority(source) {
    return this.priorities.get(source) ?? this.config.defaultPriority;
  }

  _clearCompletedCrossfade() {
    if (this.crossfade && this.nowMs >= this.crossfade.endsAtMs) {
      this.crossfade = null;
    }
  }

  _stability(nowMs) {
    const elapsedMs = Math.max(0, nowMs - this.video.sinceMs);
    const targetMs = Math.max(
      this.config.minVideoSegmentMs,
      this.video.transitionMs +
        this.video.audioCrossfadeMs +
        this.config.stabilitySettleMs,
    );
    const plannedShort =
      this.video.plannedDurationMs !== null &&
      this.video.plannedDurationMs < targetMs;
    return {
      elapsedMs,
      targetMs,
      plannedDurationMs: this.video.plannedDurationMs,
      plannedShort,
      observedShort: elapsedMs < targetMs,
      isShort: plannedShort || elapsedMs < targetMs,
    };
  }

  _commitAudio(target, atMs, reason, manual = false) {
    const previous = this.audio.source;
    const crossfadeMs = manual
      ? this.config.manualCrossfadeMs
      : this.video.audioCrossfadeMs;

    if (target === previous) {
      this.audio.mode = manual ? "manual" : "auto";
      this.audio.sinceMs = this.manualOverride ? this.audio.sinceMs : atMs;
      this.pending = null;
      return null;
    }

    this.audio = {
      source: target,
      mode: manual ? "manual" : "auto",
      sinceMs: atMs,
    };
    this.pending = null;
    this.crossfade =
      crossfadeMs > 0
        ? {
            fromSource: previous,
            toSource: target,
            startedAtMs: atMs,
            endsAtMs: atMs + crossfadeMs,
            durationMs: crossfadeMs,
            reason,
          }
        : null;
    return this.crossfade;
  }

  _decisionBase(action, reason) {
    const stability = this._stability(this.nowMs);
    return {
      action,
      reason,
      videoSource: this.video.source,
      audioSource: this.audio.source,
      outgoingDialogueActive: this._dialogueActive(this.audio.source),
      incomingDialogueActive: this._dialogueActive(this.video.source),
      outgoingPriority: this._priority(this.audio.source),
      incomingPriority: this._priority(this.video.source),
      segmentElapsedMs: stability.elapsedMs,
      stabilityTargetMs: stability.targetMs,
      observedShort: stability.observedShort,
      plannedDurationMs: stability.plannedDurationMs,
      plannedShort: stability.plannedShort,
    };
  }

  _evaluate(trigger) {
    this._clearCompletedCrossfade();
    const incoming = this.video.source;
    const outgoing = this.audio.source;
    const stability = this._stability(this.nowMs);

    if (this.manualOverride) {
      this.pending = null;
      this.lastDecision = {
        ...this._decisionBase("manual", "manual-override"),
        trigger,
        manualOverride: copy(this.manualOverride),
      };
      return;
    }

    if (incoming === outgoing) {
      this.pending = null;
      const resumed = this.audio.mode === "manual";
      if (resumed) this.audio.mode = "auto";
      this.lastDecision = {
        ...this._decisionBase("in-sync", resumed ? "manual-override-released" : "video-audio-in-sync"),
        trigger,
      };
      return;
    }

    const outgoingActive = this._dialogueActive(outgoing);
    const outgoingPriority = this._priority(outgoing);
    const incomingPriority = this._priority(incoming);
    const crossfadeBusy = this.crossfade !== null;

    if (incomingPriority > outgoingPriority && !crossfadeBusy) {
      this._commitAudio(incoming, this.nowMs, "higher-priority-source");
      this.lastDecision = {
        ...this._decisionBase("follow", "higher-priority-source"),
        trigger,
        previousAudioSource: outgoing,
        crossfade: copy(this.crossfade),
      };
      return;
    }

    const reasons = [];
    if (crossfadeBusy) reasons.push("audio-crossfade-in-progress");
    if (outgoingActive) {
      if (outgoingPriority > incomingPriority) {
        reasons.push("protected-lower-priority-dialogue");
      }
      if (stability.isShort) reasons.push("short-video-segment");
    }

    if (!outgoingActive && !crossfadeBusy) {
      this._commitAudio(incoming, this.nowMs, "outgoing-dialogue-inactive");
      this.lastDecision = {
        ...this._decisionBase("follow", "outgoing-dialogue-inactive"),
        trigger,
        previousAudioSource: outgoing,
        crossfade: copy(this.crossfade),
      };
      return;
    }

    if (!crossfadeBusy && !stability.isShort && outgoingPriority <= incomingPriority) {
      this._commitAudio(incoming, this.nowMs, "stable-video-segment");
      this.lastDecision = {
        ...this._decisionBase("follow", "stable-video-segment"),
        trigger,
        previousAudioSource: outgoing,
        crossfade: copy(this.crossfade),
      };
      return;
    }

    const releaseConditions = {
      videoStableAtMs: this.video.sinceMs + stability.targetMs,
      outgoingDialogueEnds: outgoingActive,
      audioCrossfadeEndsAtMs: this.crossfade?.endsAtMs ?? null,
      higherPrioritySourceCanOverride: true,
      manualOverrideCanOverride: true,
    };
    this.pending = {
      source: incoming,
      fromSource: outgoing,
      requestedAtMs: this.video.sinceMs,
      ageMs: stability.elapsedMs,
      reasons,
      releaseConditions,
    };
    this.lastDecision = {
      ...this._decisionBase("hold", reasons[0] ?? "suppressed"),
      trigger,
      reasons,
      pendingSource: incoming,
      releaseConditions,
    };
  }

  _emit() {
    for (const listener of this.listeners) {
      listener(this.getState());
    }
  }

  getMix(nowMs = this.nowMs) {
    const fade = this.crossfade;
    if (!fade || nowMs >= fade.endsAtMs) {
      return [{ source: this.audio.source, gain: 1 }];
    }

    const progress = clamp(
      (nowMs - fade.startedAtMs) / Math.max(1, fade.durationMs),
      0,
      1,
    );
    let outgoingGain = 1 - progress;
    let incomingGain = progress;
    if (this.config.gainCurve === "equal-power") {
      outgoingGain = Math.cos(progress * Math.PI * 0.5);
      incomingGain = Math.sin(progress * Math.PI * 0.5);
    }

    return [
      { source: fade.fromSource, gain: outgoingGain },
      { source: fade.toSource, gain: incomingGain },
    ];
  }

  getState() {
    const stability = this._stability(this.nowMs);
    const dialogue = {};
    for (const [source, activity] of this.dialogue) {
      dialogue[source] = copy(activity);
    }
    const crossfade = this.crossfade
      ? {
          ...copy(this.crossfade),
          progress: clamp(
            (this.nowMs - this.crossfade.startedAtMs) /
              Math.max(1, this.crossfade.durationMs),
            0,
            1,
          ),
        }
      : null;

    return copy({
      atMs: this.nowMs,
      revision: this.revision,
      video: {
        source: this.video.source,
        sinceMs: this.video.sinceMs,
        transitionMs: this.video.transitionMs,
        plannedDurationMs: this.video.plannedDurationMs,
        audioCrossfadeMs: this.video.audioCrossfadeMs,
        elapsedMs: stability.elapsedMs,
        isShort: stability.isShort,
        stabilityTargetMs: stability.targetMs,
      },
      audio: copy(this.audio),
      manualOverride: copy(this.manualOverride),
      dialogue,
      pending: copy(this.pending),
      crossfade,
      mix: this.getMix(),
      lastDecision: copy(this.lastDecision),
    });
  }
}
