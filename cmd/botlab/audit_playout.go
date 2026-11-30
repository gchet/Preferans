package main

import (
	"math"
	"preferans/internal/game"
)

func meanSE(values []float64) (float64, float64) {
	mean := 0.0
	for _, v := range values {
		mean += v
	}
	mean /= float64(len(values))
	if len(values) < 2 {
		return mean, 0
	}
	variance := 0.0
	for _, v := range values {
		variance += (v - mean) * (v - mean)
	}
	return mean, math.Sqrt(variance / float64(len(values)-1) / float64(len(values)))
}

// forkGain plays the rest of the deal out several times after each of the two
// options (the ace, the small card) with every seat using the same policy, and
// returns how much better the ace is for the mover's side, in points, with its
// standard error over the paired playouts.
func forkGain(c game.LabContext, chosen game.Command, small, ace game.Card, base game.LabPolicy, playouts int, seed int64) (float64, float64, bool) {
	s := c.State
	n := len(s.Players)
	declarer := s.Declarer
	value := func(r game.LabResult) float64 {
		if c.Seat == declarer {
			return r.Points(declarer)
		}
		// The defenders' side: everybody who is not the declarer (and not the dealer of four).
		total := 0.0
		for seat := 0; seat < n; seat++ {
			if seat != declarer && !(n == 4 && seat == s.Dealer) {
				total += r.Points(seat)
			}
		}
		return total
	}
	fork := base
	fork.Observe = nil
	policies := make([]game.LabPolicy, n)
	for i := range policies {
		policies[i] = fork
	}
	var gains []float64
	for k := 0; k < playouts; k++ {
		var results [2]float64
		for i, card := range []game.Card{ace, small} {
			next := s.Clone()
			command := chosen
			command.Cards = []game.Card{card}
			command.Seat = c.Seat
			command.ID = game.ID()
			command.Revision = s.Revision
			after, err := game.Apply(next, command, nil)
			if err != nil {
				return 0, 0, false
			}
			r := game.ResumeLabDeal(after, seed*100003+int64(k)*7919+1, policies)
			if r.Err != nil {
				return 0, 0, false
			}
			results[i] = value(r)
		}
		gains = append(gains, results[0]-results[1])
	}
	mean, se := meanSE(gains)
	return mean, se, true
}
