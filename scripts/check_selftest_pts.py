#!/usr/bin/env python3
"""Check SnagCapture selftest frame headers: video PTS must be evenly spaced.

Usage: SnagCapture selftest | python3 scripts/check_selftest_pts.py
"""
import struct
import sys

data = sys.stdin.buffer.read()
if not data.startswith(b"SNAG1\n"):
    sys.exit("missing SNAG1 magic header")
off = len(b"SNAG1\n")
pts = []
while off + 16 <= len(data):
    kind, flags = data[off], data[off + 1]
    value = struct.unpack_from(">q", data, off + 4)[0]
    length = struct.unpack_from(">I", data, off + 12)[0]
    off += 16 + length
    if off > len(data):
        sys.exit("truncated frame payload")
    if kind == 1:
        pts.append(value)
if len(pts) < 50:
    sys.exit(f"only {len(pts)} video frames in selftest output")
deltas = [b - a for a, b in zip(pts, pts[1:])]
bad = [d for d in deltas if not (2700 <= d <= 3300)]
if bad:
    sys.exit(f"video PTS deltas outside 30 fps tolerance: {bad[:12]} (of {len(deltas)})")
print(f"OK: {len(pts)} video frames, PTS deltas {min(deltas)}..{max(deltas)} ticks")
