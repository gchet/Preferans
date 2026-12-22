"""Train the hand evaluator on the dataset botlab gen writes.

One row of the dataset is a deal: the hands by seat, the talon, and the double-dummy tricks of
every active seat as declarer under every trump (index 4 is no-trump). A sample is one hand in
one trump: its ten cards and the tricks that hand takes as declarer. The model replaces
handTricks, the estimate the bot uses for bidding, for the discard and for the plausibility
weights, so its target is tricks, not points.

Feature layout (must match internal/game/eval10.go):

  0..31    card bits, card = suit*8 + rank, rank 0 is the seven, rank 7 the ace
  32..36   trump one-hot, index 4 is no-trump
  37..  68 per suit: length/8, leading run of top cards/8, has ace, has king, has queen,
           void, singleton, doubleton
  69       handTricks(hand, trump) / 10, the estimate the model corrects

The split is by deal, not by sample: all fifteen hands of a deal belong to the same side of
it, otherwise the same deal teaches and tests the model at once and the error looks better
than it is.
"""

import argparse
import json
import struct

import numpy as np
import torch
from torch import nn

FEATURES = 70


def suit_of(card):
    return card // 8


def rank_of(card):
    return card % 8


def hand_tricks(hand, trump):
    """The bot's own estimator (internal/game/bot_hand.go), reproduced here: the model learns
    the correction to it instead of starting from nothing."""
    suits = [0] * 4
    lengths = [0] * 4
    for card in hand:
        suits[suit_of(card)] |= 1 << rank_of(card)
        lengths[suit_of(card)] += 1
    estimate = 0.0
    for suit, mask in enumerate(suits):
        length = lengths[suit]
        top = 0
        for rank in range(7, -1, -1):
            if not mask & (1 << rank):
                break
            top += 1
        estimate += top
        for rank in range(7 - top, 2, -1):
            if not mask & (1 << rank):
                continue
            protection = length - (7 - rank)
            if protection > 0:
                estimate += max(0.0, 0.75 - (6 - rank) * 0.18)
        if suit == trump:
            estimate += max(0.0, length - top - 2) * 0.55
    if trump < 4 and lengths[trump] >= 4:
        for suit, length in enumerate(lengths):
            if suit != trump and length <= 1:
                estimate += (2 - length) * 0.35
    return min(10.0, estimate)


def features(hand, trump):
    f = np.zeros(FEATURES, dtype=np.float32)
    for card in hand:
        f[card] = 1.0
    f[32 + trump] = 1.0
    at = 37
    for suit in range(4):
        cards = [rank_of(c) for c in hand if suit_of(c) == suit]
        mask = 0
        for rank in cards:
            mask |= 1 << rank
        top = 0
        for rank in range(7, -1, -1):
            if not mask & (1 << rank):
                break
            top += 1
        f[at + 0] = len(cards) / 8.0
        f[at + 1] = top / 8.0
        f[at + 2] = 1.0 if mask & 0x80 else 0.0
        f[at + 3] = 1.0 if mask & 0x40 else 0.0
        f[at + 4] = 1.0 if mask & 0x20 else 0.0
        f[at + 5] = 1.0 if len(cards) == 0 else 0.0
        f[at + 6] = 1.0 if len(cards) == 1 else 0.0
        f[at + 7] = 1.0 if len(cards) == 2 else 0.0
        at += 8
    f[69] = hand_tricks(hand, trump) / 10.0
    return f


def load(paths, limit_deals=0):
    """Returns features, targets and the deal index of every sample.

    Two row formats are accepted. A `botlab gen` row carries the double-dummy
    tricks under all five trumps for every seat. A `botlab deals label` row
    carries the tricks an active seat actually took in the recorded contract
    under its single trump (`trump` + `taken`), one hand per seat."""
    xs, ys, deals = [], [], []
    deal = 0
    stop = limit_deals > 0
    for path in paths:
        with open(path, encoding="utf-8") as f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                if stop and deal >= limit_deals:
                    break
                row = json.loads(line)
                if "trump" in row:
                    trump = int(row["trump"])
                    taken = row.get("taken", [])
                    for at, hand in enumerate(row.get("hands", [])):
                        if len(hand) != 10 or at >= len(taken):
                            continue
                        xs.append(features(hand, trump))
                        ys.append(float(taken[at]))
                        deals.append(deal)
                    deal += 1
                    continue
                if "tricks" not in row:
                    continue
                hands, seats, tricks = row["hands"], row["seats"], row["tricks"]
                for trump in range(5):
                    for at, seat in enumerate(seats):
                        hand = hands[seat]
                        if not hand:
                            continue
                        xs.append(features(hand, trump))
                        ys.append(float(tricks[trump][at]))
                        deals.append(deal)
                deal += 1
    return (
        torch.tensor(np.stack(xs)),
        torch.tensor(ys),
        torch.tensor(deals, dtype=torch.long),
    )


class Eval10(nn.Module):
    def __init__(self, width=128, depth=2):
        super().__init__()
        layers, last = [], FEATURES
        for _ in range(depth):
            layers += [nn.Linear(last, width), nn.ELU()]
            last = width
        layers += [nn.Linear(last, 1)]
        self.net = nn.Sequential(*layers)
        self.width, self.depth = width, depth

    def forward(self, x):
        return self.net(x).squeeze(-1)


def export(model, path):
    """Writes the weights as the little-endian blob internal/game/eval10.go reads: a header
    (magic, width, depth, features) and then, per layer, weights rows and their biases."""
    weights = [m for m in model.net if isinstance(m, nn.Linear)]
    with open(path, "wb") as f:
        f.write(b"E10\x01")
        f.write(struct.pack("<BBBB", model.width, model.depth, FEATURES, 1))
        for layer in weights:
            w = layer.weight.detach().cpu().numpy().astype("<f4")
            b = layer.bias.detach().cpu().numpy().astype("<f4")
            f.write(struct.pack("<HH", w.shape[0], w.shape[1]))
            f.write(w.tobytes())
            f.write(b.tobytes())
    return path


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--data", required=True, nargs="+")
    parser.add_argument("--out", default="eval10.pt")
    parser.add_argument("--export", default="", help="write the Go blob here")
    parser.add_argument("--epochs", type=int, default=40)
    parser.add_argument("--batch", type=int, default=2048)
    parser.add_argument("--width", type=int, default=128)
    parser.add_argument("--depth", type=int, default=2)
    parser.add_argument("--lr", type=float, default=1e-3)
    parser.add_argument("--test-fraction", type=float, default=0.1)
    parser.add_argument("--limit-deals", type=int, default=0)
    args = parser.parse_args()

    device = "cuda" if torch.cuda.is_available() else "cpu"
    x, y, deals = load(args.data, args.limit_deals)
    sample_deals = deals.unique()
    cut = int(len(sample_deals) * (1 - args.test_fraction))
    train_deals = set(sample_deals[:cut].tolist())
    is_train = torch.tensor([d in train_deals for d in deals.tolist()])
    train_x, train_y, test_x, test_y = x[is_train], y[is_train], x[~is_train], y[~is_train]
    print(f"{len(x)} samples from {len(sample_deals)} deals: train {len(train_x)}, test {len(test_x)}, device {device}")
    print(f"test tricks mean {test_y.mean():.2f}, handTricks mae {(test_x[:, 69] * 10 - test_y).abs().mean():.3f}")

    model = Eval10(args.width, args.depth).to(device)
    optimiser = torch.optim.AdamW(model.parameters(), lr=args.lr, weight_decay=1e-5)
    schedule = torch.optim.lr_scheduler.CosineAnnealingLR(optimiser, args.epochs)
    loss_fn = nn.MSELoss()

    train_x, train_y = train_x.to(device), train_y.to(device)
    test_x, test_y = test_x.to(device), test_y.to(device)
    best = float("inf")
    for epoch in range(args.epochs):
        model.train()
        perm = torch.randperm(len(train_x), device=device)
        total = 0.0
        for at in range(0, len(perm), args.batch):
            index = perm[at : at + args.batch]
            loss = loss_fn(model(train_x[index]), train_y[index])
            optimiser.zero_grad()
            loss.backward()
            optimiser.step()
            total += loss.item() * len(index)
        schedule.step()
        model.eval()
        with torch.no_grad():
            predicted = model(test_x)
            mae = (predicted - test_y).abs().mean().item()
            per_trump = [
                (predicted[test_x[:, 32 + t] > 0] - test_y[test_x[:, 32 + t] > 0]).abs().mean().item()
                for t in range(5)
            ]
        print(
            f"epoch {epoch + 1:3d}  mse {total / len(train_x):.4f}  test mae {mae:.3f}"
            f"  by trump {' '.join(f'{v:.2f}' for v in per_trump)}"
        )
        if mae < best:
            best = mae
            torch.save({"model": model.state_dict(), "width": args.width, "depth": args.depth}, args.out)
            if args.export:
                export(model, args.export)
    print(f"best test mae {best:.3f} tricks -> {args.out}" + (f", {args.export}" if args.export else ""))


if __name__ == "__main__":
    main()