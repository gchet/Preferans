package game

import (
	"context"
	"fmt"
	"math"
	"math/bits"
	"math/rand"
	"testing"
	"time"
)

// referenceExact is the original unpruned minimax, kept to check the table and
// alpha-beta against.
func referenceExact(e *searchEngine, p searchPosition) [4]float64 {
	if p.trickNo == 10 {
		return e.leaf(p)
	}
	moves := p.reduceMoves(p.legal(), nil)
	best := math.Inf(-1)
	var chosen [4]float64
	for moves != 0 {
		card := Card(bits.TrailingZeros32(moves))
		moves &^= uint32(1) << card
		next := p
		next.play(card)
		result := referenceExact(e, next)
		if value := e.objective(result, p.turn); value > best {
			best, chosen = value, result
		}
	}
	return chosen
}

type ttCase struct {
	n        int
	contract *Contract
}

var ttCases = []ttCase{
	{3, nil}, {4, nil},
	{3, &Contract{Misere: true, Suit: 4}}, {4, &Contract{Misere: true, Suit: 4}},
	{3, &Contract{Level: 6, Suit: 0}}, {3, &Contract{Level: 7, Suit: 3}}, {3, &Contract{Level: 8, Suit: 4}}, {3, &Contract{Level: 10, Suit: 2}},
	{4, &Contract{Level: 6, Suit: 0}}, {4, &Contract{Level: 7, Suit: 3}}, {4, &Contract{Level: 8, Suit: 4}}, {4, &Contract{Level: 10, Suit: 2}},
}

// TestExactSearchMatchesReference compares the table and the alpha-beta search
// with the plain minimax on sampled endgames, for every seat's objective.
func TestExactSearchMatchesReference(t *testing.T) {
	for _, c := range ttCases {
		s := searchTestDeal(t, c.n, c.contract)
		rng := rand.New(rand.NewSource(int64(c.n) * 7))
		checked, pruned := 0, false
		for s.Stage == "play" {
			situation, _ := s.BotChoices(s.Actor(), nil)
			sampler, ok := newSearchSampler(situation)
			if ok && s.TrickNo >= 6 {
				p, valid := sampler.sample(rng)
				if valid {
					for _, forcePlain := range []bool{false, true} {
						e := &searchEngine{ctx: context.Background(), view: situation.View}
						e.prepare(p)
						if forcePlain {
							e.opposed = false
						}
						pruned = pruned || e.opposed
						got, ok := e.exact(p)
						if !ok {
							t.Fatal("search failed")
						}
						ref := &searchEngine{ctx: context.Background(), view: situation.View}
						want := referenceExact(ref, p)
						for seat := 0; seat < c.n; seat++ {
							if math.Abs(e.objective(got, seat)-ref.objective(want, seat)) > 1e-9 {
								t.Fatalf("n=%d contract=%+v trick=%d seat=%d plain=%v: got %v want %v", c.n, c.contract, s.TrickNo, seat, forcePlain, got, want)
							}
						}
						e.release()
					}
					checked++
				}
			}
			legal := s.LegalCards()
			s = step(t, s, s.Actor(), "play", nil, legal[rng.Intn(len(legal))])
			if s.Stage == "trick" {
				s = step(t, s, 0, "collect", nil)
			}
		}
		t.Logf("n=%d contract=%+v: %d positions equal, alpha-beta enabled=%v", c.n, c.contract, checked, pruned)
	}
}

// TestExactSearchSpeed prints the cost of the exact search from different depths
// on sampled deals (several samples per depth). Run with -v; skipped with -short.
func TestExactSearchSpeed(t *testing.T) {
	if testing.Short() {
		t.Skip()
	}
	for _, c := range []ttCase{ttCases[4], ttCases[8], ttCases[2]} {
		s := searchTestDeal(t, c.n, c.contract)
		situation, _ := s.BotChoices(s.Actor(), nil)
		sampler, ok := newSearchSampler(situation)
		if !ok {
			t.Fatal("sampler")
		}
		for _, cards := range []int{15, 18, 21, 24, 30} {
			rng := rand.New(rand.NewSource(3))
			var total time.Duration
			var worst time.Duration
			nodes := 0
			const samples = 8
			for i := 0; i < samples; i++ {
				p, _ := sampler.sample(rng)
				for p.remaining() > cards {
					moves := p.legal()
					for k := rng.Intn(bits.OnesCount32(moves)); k > 0; k-- {
						moves &= moves - 1
					}
					p.play(Card(bits.TrailingZeros32(moves)))
				}
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				e := &searchEngine{ctx: ctx, view: situation.View}
				start := time.Now()
				e.exact(p)
				d := time.Since(start)
				cancel()
				total += d
				worst = max(worst, d)
				nodes += e.nodes
				e.release()
			}
			fmt.Printf("n=%d %-8v cards=%2d  mean=%v worst=%v mean nodes=%d\n", c.n, c.contract, cards, total/samples, worst, nodes/samples)
		}
	}
}
