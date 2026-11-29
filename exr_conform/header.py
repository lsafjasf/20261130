"""Restricted EXR header parser.

Reads only the header section of an OpenEXR file (magic, version,
attributes up to the end-of-header null byte). Pixel data is never
decoded. Safety limits are enforced so malformed files fail fast.
"""

from __future__ import annotations

import struct
from dataclasses import dataclass, field

EXR_MAGIC = 20000630
MAX_HEADER_BYTES = 1 << 20
MAX_ATTR_NAME = 255
MAX_ATTR_SIZE = 1 << 20
MAX_CHANNELS = 512

PIXEL_TYPES = {0: "uint", 1: "half", 2: "float"}


class ExrHeaderError(Exception):
    """Raised when a header violates the EXR spec or our limits."""


@dataclass(frozen=True)
class Channel:
    name: str
    pixel_type: str
    x_sampling: int = 1
    y_sampling: int = 1


@dataclass
class ExrHeader:
    version: int
    is_tiled: bool
    is_multipart: bool
    is_deep: bool
    channels: dict = field(default_factory=dict)
    data_window: tuple | None = None
    display_window: tuple | None = None
    compression: int | None = None
    attributes: dict = field(default_factory=dict)

    @property
    def width(self):
        if self.data_window is None:
            return None
        x1, _, x2, _ = self.data_window
        return x2 - x1 + 1

    @property
    def height(self):
        if self.data_window is None:
            return None
        _, y1, _, y2 = self.data_window
        return y2 - y1 + 1


def _read_cstring(buf: bytes, pos: int, limit: int):
    end = buf.find(b"\x00", pos, limit)
    if end < 0:
        raise ExrHeaderError("unterminated string in header")
    try:
        return buf[pos:end].decode("ascii"), end + 1
    except UnicodeDecodeError as exc:
        raise ExrHeaderError(f"non-ascii name in header: {exc}") from exc


def _parse_chlist(data: bytes) -> dict:
    channels = {}
    pos = 0
    while True:
        if pos >= len(data):
            raise ExrHeaderError("chlist missing terminator")
        if data[pos] == 0:
            break
        name, pos = _read_cstring(data, pos, len(data))
        if pos + 16 > len(data):
            raise ExrHeaderError("truncated channel entry")
        pixel_type, _p_linear, x_samp, y_samp = struct.unpack_from(
            "<iB3xii", data, pos
        )
        pos += 16
        if pixel_type not in PIXEL_TYPES:
            raise ExrHeaderError(
                f"channel {name!r}: unknown pixel type {pixel_type}"
            )
        if len(channels) >= MAX_CHANNELS:
            raise ExrHeaderError("too many channels")
        channels[name] = Channel(name, PIXEL_TYPES[pixel_type], x_samp, y_samp)
    return channels


def _parse_box2i(data: bytes) -> tuple:
    if len(data) != 16:
        raise ExrHeaderError("box2i attribute must be 16 bytes")
    return struct.unpack("<4i", data)


def parse_header(path: str) -> ExrHeader:
    with open(path, "rb") as fh:
        buf = fh.read(MAX_HEADER_BYTES + 8)
    if len(buf) < 8:
        raise ExrHeaderError(f"{path}: file too small for EXR header")
    magic, version = struct.unpack_from("<II", buf, 0)
    if magic != EXR_MAGIC:
        raise ExrHeaderError(f"{path}: bad magic 0x{magic:08x}, not an EXR")

    is_tiled = bool(version & 0x200)
    is_multipart = bool(version & 0x1000)
    is_deep = bool(version & 0x800)
    if is_multipart:
        raise ExrHeaderError(f"{path}: multi-part EXR not supported")
    if is_deep:
        raise ExrHeaderError(f"{path}: deep-data EXR not supported")

    header = ExrHeader(
        version=version & 0xFF,
        is_tiled=is_tiled,
        is_multipart=is_multipart,
        is_deep=is_deep,
    )

    pos = 8
    while True:
        if pos >= len(buf):
            raise ExrHeaderError(f"{path}: header exceeds {MAX_HEADER_BYTES} bytes")
        if buf[pos] == 0:
            break
        name, pos = _read_cstring(buf, pos, min(pos + MAX_ATTR_NAME, len(buf)))
        attr_type, pos = _read_cstring(buf, pos, min(pos + MAX_ATTR_NAME, len(buf)))
        if pos + 4 > len(buf):
            raise ExrHeaderError(f"{path}: truncated attribute {name!r}")
        (size,) = struct.unpack_from("<I", buf, pos)
        pos += 4
        if size > MAX_ATTR_SIZE or pos + size > len(buf):
            raise ExrHeaderError(f"{path}: attribute {name!r} size {size} invalid")
        value = buf[pos : pos + size]
        pos += size

        if name == "channels" and attr_type == "chlist":
            header.channels = _parse_chlist(value)
        elif name == "dataWindow" and attr_type == "box2i":
            header.data_window = _parse_box2i(value)
        elif name == "displayWindow" and attr_type == "box2i":
            header.display_window = _parse_box2i(value)
        elif name == "compression" and attr_type == "compression":
            header.compression = value[0]
        else:
            header.attributes[name] = (attr_type, bytes(value))

    if not header.channels:
        raise ExrHeaderError(f"{path}: header declares no channels")
    if header.data_window is None:
        raise ExrHeaderError(f"{path}: header missing dataWindow")
    return header
