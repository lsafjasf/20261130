"""Write minimal synthetic EXR files (valid header, no pixel data).

Only the header needs to be well-formed: the conform tool never
decodes pixels.
"""

import struct

PIXEL_TYPE_IDS = {"uint": 0, "half": 1, "float": 2}


def _cstring(text: str) -> bytes:
    return text.encode("ascii") + b"\x00"


def _attr(name: str, attr_type: str, value: bytes) -> bytes:
    return (
        _cstring(name)
        + _cstring(attr_type)
        + struct.pack("<I", len(value))
        + value
    )


def chlist(channels) -> bytes:
    """channels: list of (name, pixel_type) in alphabetical order."""
    out = b""
    for name, ptype in sorted(channels):
        out += _cstring(name)
        out += struct.pack("<iB3xii", PIXEL_TYPE_IDS[ptype], 0, 1, 1)
    return out + b"\x00"


def box2i(x1, y1, x2, y2) -> bytes:
    return struct.pack("<4i", x1, y1, x2, y2)


def write_exr(path, channels, data_window=(0, 0, 1919, 1079),
              display_window=None, version=2):
    if display_window is None:
        display_window = data_window
    header = struct.pack("<II", 20000630, version)
    header += _attr("channels", "chlist", chlist(channels))
    header += _attr("compression", "compression", b"\x00")
    header += _attr("dataWindow", "box2i", box2i(*data_window))
    header += _attr("displayWindow", "box2i", box2i(*display_window))
    header += _attr("lineOrder", "lineOrder", b"\x00")
    header += _attr("pixelAspectRatio", "float", struct.pack("<f", 1.0))
    header += _attr("screenWindowCenter", "v2f", struct.pack("<2f", 0.0, 0.0))
    header += _attr("screenWindowWidth", "float", struct.pack("<f", 1.0))
    header += b"\x00"
    with open(path, "wb") as fh:
        fh.write(header)
