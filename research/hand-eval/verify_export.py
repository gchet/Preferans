"""Writes the golden estimates that internal/game/eval10_test.go compares Go against.

The Go network reads the exported blob; this script reads the same blob in Python and writes
what it computes for a few hands. If the two disagree, the bot scores hands differently from
the model that was trained, which would be invisible otherwise.
"""
import json
import struct
import sys

import numpy as np

sys.path.insert(0, "research/hand-eval")
from train import features

with open("internal/game/eval10.bin", "rb") as f:
    blob = f.read()
assert blob[:3] == b"E10"
width, depth, count, trained = struct.unpack("<BBBB", blob[4:8])
at, last = 8, count
layers = []
for _ in range(depth + 1):
    out, got_in = struct.unpack("<HH", blob[at : at + 4])
    at += 4
    assert got_in == last, (got_in, last)
    w = np.frombuffer(blob, dtype="<f4", count=out * got_in, offset=at).reshape(out, got_in).astype(np.float64)
    at += out * got_in * 4
    b = np.frombuffer(blob, dtype="<f4", count=out, offset=at).astype(np.float64)
    at += out * 4
    layers.append((w, b))
    last = out
assert at == len(blob), (at, len(blob))


def estimate(hand, trump):
    x = features(hand, trump).astype(np.float64)
    for i, (w, b) in enumerate(layers):
        x = w @ x + b
        if i < len(layers) - 1:
            x = np.where(x > 0, x, np.expm1(x))
    return float(x[0])


strong = [7, 15, 23, 31, 6, 14, 22, 30, 5, 13]
weak = [0, 1, 2, 3, 8, 9, 10, 11, 16, 17]
mixed = [0, 8, 16, 24, 1, 9, 17, 25, 4, 7]
cases = []
for hand in (strong, weak, mixed):
    for trump in range(5):
        cases.append({"hand": hand, "trump": trump, "estimate": round(estimate(hand, trump), 6)})
with open("internal/game/testdata/eval10_estimates.json", "w", encoding="utf-8") as f:
    json.dump({"trained": bool(trained), "cases": cases}, f)
print(f"{len(cases)} cases, trained={bool(trained)}, layers={[w.shape for w, _ in layers]}")
print("strong spades", cases[0]["estimate"], "weak spades", cases[5]["estimate"])