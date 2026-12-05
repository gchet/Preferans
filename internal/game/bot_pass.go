package game

import "context"

// Value of passing for a concrete hand, by simulation of the all-pass deal (raspasy).
//
// Passing is not worth zero: when the other bidders pass too, the deal is played as raspasy,
// and a hand full of aces takes many tricks there and pays dearly. The old estimate was a
// table by the number of aces; here the hidden hands and the talon are sampled, the raspasy
// is played out with the search's rollout heuristic and scored with the real scorer at the
// price the next raspasy would have. Samples in which a bidder still to speak holds a hand
// that the base bot would bid on are not raspasy: passing then leaves the bidder in defence,
// which is worth SimOptions.PassValue.

// simWouldBid is the base bot's own bidding test on a hidden hand: a hand it would bid on is
// one the bidders after us would probably bid on. shift moves the tricks threshold.
func simWouldBid(hand []Card, shift float64) bool {
	if misereRisk(hand) < 1.6 {
		return true
	}
	for suit := 0; suit <= 4; suit++ {
		if handTricks(hand, suit)+0.65 >= 6.1+shift {
			return true
		}
	}
	return false
}

// simNextPassPrice is the price of the raspasy that would follow the current auction.
func simNextPassPrice(v View) int {
	prices := v.Rules.PassPrices
	if len(prices) == 0 {
		prices = DefaultRules().PassPrices
	}
	if len(prices) == 0 {
		return 1
	}
	return prices[min(max(v.PassStreak, 0), len(prices)-1)]
}

// scorePass scores a played all-pass deal for every seat.
func (e *simEvaluator) scorePass(taken [4]int, price int) [4]float64 {
	key := simScoreKey{contract: Contract{Level: -1, Suit: price}, declarer: -1}
	for i := 0; i < 4; i++ {
		key.taken[i] = int8(taken[i])
	}
	if r, ok := e.cache[key]; ok {
		return r
	}
	n := e.n
	v := e.v
	s := &State{Players: make([]Player, n), Rules: &v.Rules, Target: v.Target, Stage: "play",
		AllPass: true, Dealer: v.Dealer, PassPrice: price, TrickNo: 10,
		Taken: append([]int(nil), taken[:n]...), Defence: make([]int, n),
		Pool: make([]int, n), Mountain: make([]int, n), Whists: matrix(n)}
	s.score()
	var r [4]float64
	for i, value := range s.ResultNumerators() {
		r[i] = simPoints(value, n)
	}
	e.cache[key] = r
	return r
}

// passPlayout plays an all-pass deal to the end with the rollout heuristic for every seat
// and returns the tricks taken by each seat. The first two tricks are led from the talon.
func (e *simEvaluator) passPlayout(hands [4]uint32, talon [2]Card) [4]int {
	p := searchPosition{dealer: -1, declarer: -1, turn: e.active[0], active: e.active, hands: hands, allPass: true, talon: talon}
	seat := -1
	if e.n == 4 {
		p.dealer = e.v.Dealer
		seat = e.v.Dealer
	}
	p.trick[0] = Play{Seat: seat, Card: talon[0]}
	p.trickLen = 1
	for p.trickNo < 10 {
		moves := p.legal()
		if moves == 0 {
			break
		}
		p.play(p.rolloutCard(moves, e.rng))
	}
	return p.taken
}

// simPassValue estimates the value of passing now for the bidder's own hand. The bool is
// false when passing is not a plain pass (somebody has bid already) or the context ends.
func simPassValue(ctx context.Context, opt *SimOptions, v View, seed int64) (float64, bool) {
	if v.Stage != "auction" || len(v.Hand) != 10 || v.Bid != nil {
		return 0, false
	}
	e := newSimEvaluator(v, seed^0x5eed)
	me := v.Seat
	at := -1
	for i, seat := range e.active {
		if seat == me {
			at = i
		}
	}
	if at < 0 {
		return 0, false
	}
	later := e.active[at+1:]
	price := simNextPassPrice(v)
	mine := simMask(v.Hand)
	total := 0.0
	for s := 0; s < opt.Samples; s++ {
		if ctx.Err() != nil {
			return 0, false
		}
		u := e.unknown(mine)
		hands := e.seats(me, mine, simMask(u[2:12]), simMask(u[12:22]))
		bidder := false
		for _, seat := range later {
			bidder = bidder || simWouldBid(simCards(hands[seat]), opt.PassSimShift)
		}
		if bidder {
			total += opt.PassValue
			continue
		}
		taken := e.passPlayout(hands, [2]Card{u[0], u[1]})
		total += e.scorePass(taken, price)[me]
	}
	return total / float64(opt.Samples), true
}

// simPassBaseline is the value of passing that a contract has to beat: the simulated value
// of the hand when PassSim is on and passing is a plain pass, otherwise the table by aces.
func simPassBaseline(ctx context.Context, opt *SimOptions, v View, seed int64) float64 {
	if opt.PassSim > 0 {
		if value, ok := simPassValue(ctx, opt, v, seed); ok {
			return opt.PassSim*value + (1-opt.PassSim)*opt.PassValue
		}
	}
	pass := opt.PassValue
	if opt.PassAces > 0 {
		aces := 0
		for _, card := range v.Hand {
			if card.Rank() == 7 {
				aces++
			}
		}
		pass -= opt.PassAces * simPassPenalty[min(aces, 4)]
	}
	return pass
}
