#!/usr/bin/env python3
"""Generate a small solid-colour PNG used by the seller seed script.

Usage: make-sample-image.py <output.png> [r] [g] [b]
"""
import struct
import sys
import zlib


def chunk(kind: bytes, data: bytes) -> bytes:
    return struct.pack(">I", len(data)) + kind + data + struct.pack(">I", zlib.crc32(kind + data) & 0xFFFFFFFF)


def main() -> int:
    if len(sys.argv) < 2:
        print(__doc__.strip(), file=sys.stderr)
        return 1
    path = sys.argv[1]
    red = int(sys.argv[2]) if len(sys.argv) > 2 else 32
    green = int(sys.argv[3]) if len(sys.argv) > 3 else 96
    blue = int(sys.argv[4]) if len(sys.argv) > 4 else 168
    width = height = 480

    raw = b"".join(b"\x00" + bytes([red, green, blue]) * width for _ in range(height))
    png = b"\x89PNG\r\n\x1a\n"
    png += chunk(b"IHDR", struct.pack(">IIBBBBB", width, height, 8, 2, 0, 0, 0))
    png += chunk(b"IDAT", zlib.compress(raw, 9))
    png += chunk(b"IEND", b"")

    with open(path, "wb") as handle:
        handle.write(png)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
