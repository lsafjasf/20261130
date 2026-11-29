"""Linear keyframe tracks with endpoint hold."""

from __future__ import annotations

from dataclasses import dataclass
from typing import Callable, Generic, TypeVar

T = TypeVar("T")


@dataclass(frozen=True)
class Keyframe(Generic[T]):
    frame: float
    value: T


@dataclass(frozen=True)
class Track(Generic[T]):
    keyframes: tuple[Keyframe[T], ...]
    interpolate: Callable[[T, T, float], T]

    def __post_init__(self) -> None:
        if not self.keyframes:
            raise ValueError("track must contain at least one keyframe")
        frames = [key.frame for key in self.keyframes]
        if any(b <= a for a, b in zip(frames, frames[1:])):
            raise ValueError("track keyframes must be strictly ordered")

    @property
    def is_static(self) -> bool:
        first = self.keyframes[0].value
        return all(key.value == first for key in self.keyframes[1:])

    def sample(self, frame: float) -> T:
        keys = self.keyframes
        if frame <= keys[0].frame:
            return keys[0].value
        if frame >= keys[-1].frame:
            return keys[-1].value
        for left, right in zip(keys, keys[1:]):
            if left.frame <= frame <= right.frame:
                span = right.frame - left.frame
                amount = 0.0 if span == 0 else (frame - left.frame) / span
                return self.interpolate(left.value, right.value, amount)
        return keys[-1].value


def lerp_number(left: float, right: float, amount: float) -> float:
    return left + (right - left) * amount


def lerp_rect(left, right, amount: float):
    return type(left)(
        lerp_number(left.x, right.x, amount),
        lerp_number(left.y, right.y, amount),
        lerp_number(left.width, right.width, amount),
        lerp_number(left.height, right.height, amount),
    )


def lerp_rect_tuple(left: tuple, right: tuple, amount: float):
    if len(left) != len(right):
        raise ValueError("text bound keyframes must have the same region count")
    return tuple(lerp_rect(a, b, amount) for a, b in zip(left, right))


def lerp_transform(left, right, amount: float):
    return type(left)(
        **{
            field: lerp_number(getattr(left, field), getattr(right, field), amount)
            for field in left.__dataclass_fields__
        }
    )
