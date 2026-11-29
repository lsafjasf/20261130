"""Domain errors for latency reconstruction and runtime compensation."""


class LatencyCompensationError(Exception):
    """Base class for errors raised by this package."""


class InvalidLatencyError(LatencyCompensationError, ValueError):
    """A latency value, time, or sample rate is invalid."""


class MissingLatencyError(LatencyCompensationError):
    """Latency is unknown and must not be treated as zero."""

    def __init__(
        self,
        chain: str,
        at_seconds: float,
        detail: str = "no declared latency and no usable impulse response",
    ) -> None:
        self.chain = chain
        self.at_seconds = at_seconds
        self.detail = detail
        super().__init__(
            f"latency for chain {chain!r} at {at_seconds:.6f}s is unknown: {detail}"
        )


class ImpulseResponseError(LatencyCompensationError, ValueError):
    """An impulse response is empty, silent, or malformed."""


class UnknownChainError(LatencyCompensationError, KeyError):
    """A frame or lookup referred to a chain absent from the compensation map."""


class FrameFormatError(LatencyCompensationError, ValueError):
    """A runtime frame does not contain exactly the mapped chains."""


class DelayRangeError(LatencyCompensationError, ValueError):
    """A requested delay exceeds the allocated delay-line capacity."""

