"""Error taxonomy for the director engine.

Callers distinguish *transient* device faults (network jitter, timeouts) that
are worth retrying from hard precondition/rollback failures that are not.
"""


class DirectorError(Exception):
    """Base class for all director-engine errors."""


class DeviceUnreachable(DirectorError):
    """Transient transport failure, e.g. network jitter or command timeout.

    The switcher state is unknown after this error, so the step is retried
    with idempotent commands rather than assumed failed.
    """


class PreconditionFailed(DirectorError):
    """A dependency check failed before the step was allowed to mutate state."""


class VerificationFailed(DirectorError):
    """Post-action read-back shows the device is not in the expected state."""


class RollbackError(DirectorError):
    """Compensation could not restore the last complete scene. Manual take-over
    is required; the report is marked ``ROLLBACK_FAILED`` and raised loudly."""
