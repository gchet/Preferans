"""Writes the golden feature vectors that internal/game/eval10_test.go compares Go against.

The Go feature code must be identical to the Python one used in training: if the two disagree,
the weights are applied to an input the model never saw. The hands are fixed, so the file is
reproducible.
"""
import json
import random
import sys

sys.path.insert(0, "research/hand-eval")
from train import features

deck = list(range(32))
rng = random.Random(20261209)
cases = []
for _ in range(10):
    rng.shuffle(deck)
    hand = sorted(deck[:10])
    for trump in range(5):
        cases.append(
            {
                "hand": hand,
                "trump": trump,
                "features": [round(float(v), 6) for v in features(hand, trump)],
            }
        )
with open("internal/game/testdata/eval10_features.json", "w", encoding="utf-8") as f:
    json.dump({"cases": cases}, f)
print(f"{len(cases)} cases")