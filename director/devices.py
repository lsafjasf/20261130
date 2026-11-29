"""Switcher abstraction with an in-memory mock used for tests and demos.

All mutating commands are idempotent, so retrying after a transport error can
never double-apply a switch. Every mutation is confirmed by read-back through
:meth:`MockSwitcher.snapshot`; the engine never trusts a command's return.
"""

from __future__ import annotations

from collections import defaultdict, deque

from .errors import DeviceUnreachable
from .models import SceneState

# Fault events consumed in order per action:
#   None          -> command lands normally
#   "jitter"      -> transient transport error (network jitter/timeout)
#   "stuck"       -> transport stays down
#   "silent_drop" -> command is acknowledged but never reaches the mixer


class MockSwitcher:
    """Deterministic mock of a video switcher with audio-follow support."""

    def __init__(self, initial: SceneState | None = None) -> None:
        scene = initial or SceneState(program="CAM1", audio_source="CAM1")
        self._program = scene.program
        self._audio_source = scene.audio_source
        self._faults: dict[str, deque[str | None]] = defaultdict(deque)
        self.calls: list[tuple[str, dict]] = []

    def inject_faults(self, action: str, events: list[str | None]) -> None:
        """Queue per-attempt fault events for ``action`` (FIFO)."""
        self._faults[action].extend(events)

    def _transport(self, action: str) -> bool:
        """Consume the next queued fault. Return True if the payload is dropped."""
        if not self._faults[action]:
            return False
        event = self._faults[action].popleft()
        if event in ("jitter", "stuck"):
            raise DeviceUnreachable(f"{action}: network jitter, no ack from mixer")
        if event == "silent_drop":
            # ACK looks fine but the command never reaches the mixer.
            return True
        return False

    def cut_to(self, camera: str) -> None:
        """Take ``camera`` to program (idempotent)."""
        dropped = self._transport("cut_to")
        self.calls.append(("cut_to", {"camera": camera}))
        if not dropped:
            self._program = camera

    def audio_follow(self, source: str) -> None:
        """Pin the on-air audio bus to ``source`` (idempotent)."""
        dropped = self._transport("audio_follow")
        self.calls.append(("audio_follow", {"source": source}))
        if not dropped:
            self._audio_source = source

    def restore(self, scene: SceneState) -> None:
        """Compensating action: force both buses back to a saved scene."""
        dropped = self._transport("restore")
        self.calls.append(("restore", scene.to_dict()))
        if not dropped:
            self._program = scene.program
            self._audio_source = scene.audio_source

    def snapshot(self) -> SceneState:
        """Read back the real mixer state (the source of truth)."""
        return SceneState(program=self._program, audio_source=self._audio_source)
