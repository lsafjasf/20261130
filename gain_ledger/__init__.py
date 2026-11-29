"""Per-sample gain ledger for a DAW-style gain chain.

The chain is split into four independent gain accounts, applied in a fixed
order:

    source -> clip gain -> clip automation -> channel fader -> master trim

Each stage owns its own ledger (per-sample linear gain), so the total gain
can be audited sample by sample instead of being inferred from the export.
"""

from .stages import ClipAutomation, ClipGain, ChannelFader, MasterTrim
from .ledger import GainLedger, StageReport, AuditReport

__all__ = [
    "ClipAutomation",
    "ClipGain",
    "ChannelFader",
    "MasterTrim",
    "GainLedger",
    "StageReport",
    "AuditReport",
]
