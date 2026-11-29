"""Frame-accurate conform support for animated titles and subtitles."""

from .conform import ConformResult, RenderProfile, conform_timeline
from .errors import (
    ConformError,
    FlatRenderRefused,
    InputValidationError,
    UnsupportedEffectError,
)
from .geometry import Affine, Rect
from .model import Timeline, parse_timeline

__all__ = [
    "Affine",
    "ConformError",
    "ConformResult",
    "FlatRenderRefused",
    "InputValidationError",
    "Rect",
    "RenderProfile",
    "Timeline",
    "UnsupportedEffectError",
    "conform_timeline",
    "parse_timeline",
]
