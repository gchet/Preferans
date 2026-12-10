package game

import (
	"context"
	"math"
	"math/rand"
)

// LabExactDeal solves a dealt deal exactly with the search's transposition-table solver and
// returns the points every seat gets for the contract, with both defenders whisting. The
// solver sees all three hands: this is the double-dummy result, the label the lab trains an
// evaluator on. The points are in the terminal units of the search (divided by the number of
// players), not in the application's per-tens units; the lab compares them with each other.
//
// It reads the hidden hands, so it is a laboratory tool only: the bot never calls it.
func LabExactDeal(players int, deck []Card, contract Contract, declarer int) ([4]float64, bool) {
	s, err := New(players, 30)
	if err != nil {
		return [4]float64{}, false
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(deck); err != nil {
		return [4]float64{}, false
	}
	s.Contract, s.Declarer = &contract, declarer
	s.Defenders = nil
	for _, seat := range s.Active() {
		if seat != declarer {
			s.Defenders = append(s.Defenders, seat)
		}
	}
	s.Defence = make([]int, players)
	for seat := range s.Defence {
		s.Defence[seat] = 2
	}
	var hands [4]uint32
	for seat, cards := range s.Hands {
		hands[seat] = cardMask(cards)
	}
	var active [3]int
	for i, seat := range s.Active() {
		active[i] = seat
	}
	p := searchPosition{dealer: -1, declarer: declarer, turn: active[0], contract: contract, active: active, hands: hands}
	if players == 4 {
		p.dealer = s.Dealer
	}
	e := &searchEngine{ctx: context.Background(), view: s.View(declarer), rng: rand.New(rand.NewSource(1))}
	defer e.release()
	return e.exact(p)
}

// LabExactTricks is the double-dummy trick distribution of a dealt deal: the solver plays it
// out exactly and the value it returns is mapped back to the distribution that produced it,
// so the lab gets the label a hand evaluator needs (tricks, not points).
func LabExactTricks(players int, deck []Card, contract Contract, declarer int) ([4]int, bool) {
	s, err := New(players, 30)
	if err != nil {
		return [4]int{}, false
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(deck); err != nil {
		return [4]int{}, false
	}
	s.Contract, s.Declarer = &contract, declarer
	s.Defenders = nil
	for _, seat := range s.Active() {
		if seat != declarer {
			s.Defenders = append(s.Defenders, seat)
		}
	}
	s.Defence = make([]int, players)
	for seat := range s.Defence {
		s.Defence[seat] = 2
	}
	var hands [4]uint32
	for seat, cards := range s.Hands {
		hands[seat] = cardMask(cards)
	}
	var active [3]int
	for i, seat := range s.Active() {
		active[i] = seat
	}
	p := searchPosition{dealer: -1, declarer: declarer, turn: active[0], contract: contract, active: active, hands: hands}
	if players == 4 {
		p.dealer = s.Dealer
	}
	e := &searchEngine{ctx: context.Background(), view: s.View(declarer), rng: rand.New(rand.NewSource(1))}
	defer e.release()
	value, ok := e.exact(p)
	if !ok {
		return [4]int{}, false
	}
	return labTricksFromValue(e, p, value)
}

// labTricksFromValue maps an exact value back to the trick distribution that produced it: the
// search ends at one of the 66 distributions, and its terminal score identifies it. The bias
// the search adds for safety is reproduced here, so the match is exact.
func labTricksFromValue(e *searchEngine, p searchPosition, target [4]float64) ([4]int, bool) {
	q := p
	for a := 0; a <= 10; a++ {
		for b := 0; a+b <= 10; b++ {
			q.taken = [4]int{}
			q.taken[q.active[0]], q.taken[q.active[1]] = a, b
			q.taken[q.active[2]] = 10 - a - b
			vec := e.terminal(q)
			if !q.allPass {
				if q.contract.Misere {
					vec[q.declarer] -= trickBias * float64(q.taken[q.declarer])
				} else {
					for _, seat := range q.active {
						vec[seat] += trickBias * float64(q.taken[seat])
					}
				}
			}
			match := true
			for i := range vec {
				if math.Abs(vec[i]-target[i]) > 1e-9 {
					match = false
					break
				}
			}
			if match {
				return q.taken, true
			}
		}
	}
	return [4]int{}, false
}
// LabDeal splits a deck the way the engine deals: ten cards to each active seat in play order
// and two to the talon. The lab uses it to record the hands of a generated deal.
func LabDeal(players int, deck []Card) ([][]Card, []Card, []int, bool) {
	s, err := New(players, 30)
	if err != nil {
		return nil, nil, nil, false
	}
	if err := s.deal(deck); err != nil {
		return nil, nil, nil, false
	}
	hands := make([][]Card, players)
	for seat, cards := range s.Hands {
		hands[seat] = append([]Card(nil), cards...)
	}
	return hands, append([]Card(nil), s.Talon...), s.Active(), true
}
