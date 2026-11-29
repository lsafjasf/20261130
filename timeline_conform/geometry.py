"""Small, dependency-free 2D geometry primitives."""

from __future__ import annotations

from dataclasses import dataclass
from math import isfinite

EPSILON = 1e-6


def _finite(value: float, name: str) -> float:
    number = float(value)
    if not isfinite(number):
        raise ValueError(f"{name} must be finite")
    return number


@dataclass(frozen=True)
class Rect:
    x: float
    y: float
    width: float
    height: float

    def __post_init__(self) -> None:
        for name in ("x", "y", "width", "height"):
            _finite(getattr(self, name), name)
        if self.width <= 0 or self.height <= 0:
            raise ValueError("rect width and height must be positive")

    @property
    def right(self) -> float:
        return self.x + self.width

    @property
    def bottom(self) -> float:
        return self.y + self.height

    @property
    def center(self) -> tuple[float, float]:
        return (self.x + self.width / 2.0, self.y + self.height / 2.0)

    def corners(self) -> list[tuple[float, float]]:
        return [
            (self.x, self.y),
            (self.right, self.y),
            (self.right, self.bottom),
            (self.x, self.bottom),
        ]

    def scaled(self, sx: float, sy: float) -> "Rect":
        return Rect(self.x * sx, self.y * sy, self.width * sx, self.height * sy)

    def as_list(self, digits: int | None = None) -> list[float]:
        values = [self.x, self.y, self.width, self.height]
        return [round(v, digits) for v in values] if digits is not None else values


@dataclass(frozen=True)
class Affine:
    """Maps (x, y) to (a*x + c*y + e, b*x + d*y + f)."""

    a: float = 1.0
    b: float = 0.0
    c: float = 0.0
    d: float = 1.0
    e: float = 0.0
    f: float = 0.0

    def apply(self, x: float, y: float) -> tuple[float, float]:
        return (self.a * x + self.c * y + self.e, self.b * x + self.d * y + self.f)

    def compose(self, other: "Affine") -> "Affine":
        """Return a matrix that applies ``other`` first, then ``self``."""
        return Affine(
            a=self.a * other.a + self.c * other.b,
            b=self.b * other.a + self.d * other.b,
            c=self.a * other.c + self.c * other.d,
            d=self.b * other.c + self.d * other.d,
            e=self.a * other.e + self.c * other.f + self.e,
            f=self.b * other.e + self.d * other.f + self.f,
        )

    @classmethod
    def scale(cls, sx: float, sy: float) -> "Affine":
        return cls(a=sx, d=sy)

    @classmethod
    def translate(cls, tx: float, ty: float) -> "Affine":
        return cls(e=tx, f=ty)

    def as_list(self, digits: int | None = None) -> list[float]:
        values = [self.a, self.b, self.c, self.d, self.e, self.f]
        return [round(v, digits) for v in values] if digits is not None else values


@dataclass(frozen=True)
class Overflow:
    left: float
    right: float
    top: float
    bottom: float

    @property
    def maximum(self) -> float:
        return max(self.left, self.right, self.top, self.bottom)

    @property
    def outside(self) -> bool:
        return self.maximum > EPSILON

    def as_dict(self, digits: int | None = None) -> dict[str, float]:
        values = {
            "left": self.left,
            "right": self.right,
            "top": self.top,
            "bottom": self.bottom,
            "max": self.maximum,
        }
        if digits is None:
            return values
        return {key: round(value, digits) for key, value in values.items()}


def transform_rect(rect: Rect, matrix: Affine) -> list[tuple[float, float]]:
    return [matrix.apply(x, y) for x, y in rect.corners()]


def transformed_bounds(points: list[tuple[float, float]]) -> Rect:
    xs = [point[0] for point in points]
    ys = [point[1] for point in points]
    return Rect(min(xs), min(ys), max(xs) - min(xs), max(ys) - min(ys))


def overflow_against_rect(
    points: list[tuple[float, float]], container: Rect
) -> Overflow:
    """Measure how far a convex quad extends past an axis-aligned rectangle."""
    xs = [point[0] for point in points]
    ys = [point[1] for point in points]
    return Overflow(
        left=max(0.0, container.x - min(xs)),
        right=max(0.0, max(xs) - container.right),
        top=max(0.0, container.y - min(ys)),
        bottom=max(0.0, max(ys) - container.bottom),
    )
