package game

import (
	"context"
	"math"
	"sort"
)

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
// one the bidders after us would probably bid on. shift moves the tricks threshold, level is
// the lowest contract the rules allow here (after a raspasy, the pass-exit level).
func simWouldBid(opt *SimOptions, hand []Card, level int) bool {
	if misereRisk(hand) < 1.6 {
		return true
	}
	need := 6.1 + opt.PassSimShift + simBidLevelStep*float64(level-6)
	for suit := 0; suit <= 4; suit++ {
		if simTricks(opt, true, hand, suit)+0.65 >= need {
			return true
		}
	}
	return false
}

// simBidFloor is the lowest ordinary contract the auction allows now: six, or the pass-exit
// level after a raspasy when the pass-value model is told to respect it.
func simBidFloor(opt *SimOptions, v View) int {
	if !opt.PassExitStreak || v.PassStreak <= 0 {
		return 6
	}
	exit := v.Rules.PassExit
	if exit < 6 {
		exit = DefaultRules().PassExit
	}
	return exit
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
	risk := 0.0
	riskFrom := max(opt.PassRiskMinStreak, 1)
	if opt.PassRisk > 0 && v.PassStreak >= riskFrom {
		risk = min(opt.PassRisk, 0.5)
	}
	// BidRisk is the host's aggressiveness knob and applies at every raspasy price. It is not
	// the quantile itself (a bigger percentile there means a *less* pessimistic pass), but the
	// share of the way from the mean to the 5th percentile: 0 keeps the mean, 0.05 prices the
	// pass a little closer to its tail, 1 prices it at the tail outright. The mean suits a
	// player who discards well; the tail suits a hand that keeps its tricks and pays.
	bidRisk := min(max(opt.BidRisk, 0), 1)
	mine := simMask(v.Hand)
	total := 0.0
	var values []float64
	for s := 0; s < opt.Samples; s++ {
		if ctx.Err() != nil {
			return 0, false
		}
		u := e.unknown(mine)
		hands := e.seats(me, mine, simMask(u[2:12]), simMask(u[12:22]))
		bidder := false
		for _, seat := range later {
			bidder = bidder || simWouldBid(opt, simCards(hands[seat]), simBidFloor(opt, v))
		}
		value := opt.PassValue
		if !bidder {
			taken := e.passPlayout(hands, [2]Card{u[0], u[1]})
			value = e.scorePass(taken, price)[me]
		}
		values = append(values, value)
		total += value
	}
	mean := total / float64(opt.Samples)
	if risk <= 0 && bidRisk <= 0 {
		return mean, true
	}
	sort.Float64s(values)
	if bidRisk > 0 {
		if q := values[min(len(values)-1, int(0.05*float64(len(values))))]; q < mean {
			mean -= bidRisk * (mean - q)
		}
	}
	if risk > 0 {
		// The deal is dear: price the pass at its lower quantile, never above the mean.
		if q := values[min(len(values)-1, int(risk*float64(len(values))))]; q < mean {
			return q, true
		}
	}
	return mean, true
}

// simPassBaseline is the value of passing that a contract has to beat: the simulated value
// of the hand when PassSim is on and passing is a plain pass, otherwise the table by aces.
// simPassBaseline is the value of passing that a contract has to beat. Passing is worth a
// played deal, not zero: the all-pass deal of the hand when nobody has bid yet (simPassValue),
// or the defence of the contract somebody has bid (simDefendValue). PassSim blends that
// simulation with PassValue; without it the old table by aces stays.
func simPassBaseline(ctx context.Context, opt *SimOptions, v View, auction []AuctionCall, seed int64) float64 {
	// Passing with somebody's bid on the table means defending that contract: the deal can no
	// longer end in pass-out, so the all-pass value would price a game that is not available.
	// The order matters, not just the setting: with both weights on, PassSim used to win and
	// return before the defence was ever simulated.
	if opt.DefendSim > 0 {
		if bidder, _ := simLastBid(auction); bidder >= 0 && bidder != v.Seat {
			if value, ok := simDefendValue(ctx, opt, v, auction, seed); ok {
				return opt.DefendSim*value + (1-opt.DefendSim)*opt.PassValue
			}
		}
	}
	if opt.PassSim > 0 {
		if value, ok := simPassValue(ctx, opt, v, seed); ok {
			return opt.PassSim*value + (1-opt.PassSim)*opt.PassValue
		}
	}
	if opt.DefendSim > 0 {
		if value, ok := simDefendValue(ctx, opt, v, auction, seed); ok {
			return opt.DefendSim*value + (1-opt.DefendSim)*opt.PassValue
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

// Bidding strength in the units of handTricks: the base bot bids a contract of level L when
// the hand is worth about L-0.55 tricks (simWouldBid), so the same scale serves as the
// likelihood model of the other bidders.
const (
	simBidNeed      = 5.45 // handTricks at which the base bot bids level 6
	simBidLevelStep = 1.0  // tricks between neighbouring levels
)

// simHandStrength is the base bot's view of a ten-card hand: the tricks it takes in its best
// trump and that trump.
func simHandStrength(opt *SimOptions, hand []Card) (float64, int) {
	best, suit := 0.0, 0
	for s := 0; s <= 4; s++ {
		if value := simTricks(opt, true, hand, s); value > best {
			best, suit = value, s
		}
	}
	return best, suit
}

func simSigmoid(x float64) float64 { return 1 / (1 + math.Exp(-x)) }

// simBidChance is the probability that a hand of this strength bids a contract of this level.
func simBidChance(strength float64, level int, sigma float64) float64 {
	need := simBidNeed + simBidLevelStep*float64(level-6)
	return simSigmoid((strength - need) / sigma)
}

// simAuctionWeight says how plausible a sampled deal is, given what the other seats said in
// the auction: a seat that bid a contract of some level should hold a hand worth about that
// much, and a seat that passed everything should hold a weaker one. The deals are drawn
// uniformly, so the weight is the likelihood ratio against "the calls say nothing".
//
// This is the cheap half of Kermit's inference: it uses the bot's own strength scale instead
// of a learned model, and only the seats whose hands are known (the defenders; the declarer's
// talon and discard make his hand a different story, which Belief and DiscardBeta cover).
func simAuctionWeight(opt *SimOptions, hands [4]uint32, auction []AuctionCall, me int) float64 {
	sigma := opt.BidSigma
	if sigma <= 0 || len(auction) == 0 {
		return 1
	}
	var top [4]*Contract
	var passed [4]bool
	for i := range auction {
		call := auction[i]
		if call.Seat < 0 || call.Seat >= 4 || call.Seat == me || hands[call.Seat] == 0 {
			continue
		}
		switch call.Action {
		case "bid":
			if call.Contract == nil || call.Contract.Misere {
				// A misere bid says little about tricks in a suit; leave the seat unweighted.
				passed[call.Seat] = false
				continue
			}
			if top[call.Seat] == nil || call.Contract.Rank() > top[call.Seat].Rank() {
				top[call.Seat] = call.Contract
			}
		case "pass":
			passed[call.Seat] = true
		}
	}
	w := 1.0
	for seat := 0; seat < 4; seat++ {
		if hands[seat] == 0 {
			continue
		}
		strength, _ := simHandStrength(opt, simCards(hands[seat]))
		if contract := top[seat]; contract != nil {
			w *= math.Max(simBidChance(strength, contract.Level, sigma), 1e-3)
			continue
		}
		if passed[seat] {
			// Passing everything: the hand was not worth a level 6 bid.
			w *= math.Max(1-simBidChance(strength, 6, sigma), 1e-3)
		}
	}
	return w
}

// simLastBid is the highest bid so far and the seat that made it.
func simLastBid(auction []AuctionCall) (int, *Contract) {
	seat, contract := -1, (*Contract)(nil)
	for i := range auction {
		call := auction[i]
		if call.Action != "bid" || call.Contract == nil || call.Contract.Misere {
			continue
		}
		if contract == nil || call.Contract.Rank() > contract.Rank() {
			seat, contract = call.Seat, call.Contract
		}
	}
	return seat, contract
}

// simDefendValue estimates the value of passing when somebody has bid already: the bidder
// plays that contract and the passer defends it. The hidden hands are sampled; a bidder still
// to speak is assumed to raise when the base bot's rule would bid on the hand, so the contract
// defended is the one the auction is likely to end with. Only three-player deals are covered:
// in a four-player deal the dealer's share of the unknown cards is not a hand.
func simDefendValue(ctx context.Context, opt *SimOptions, v View, auction []AuctionCall, seed int64) (float64, bool) {
	if v.Stage != "auction" || len(v.Hand) != 10 || v.Bid == nil || v.Bid.Misere || len(v.Players) != 3 {
		return 0, false
	}
	// A bot that passes on whists takes nothing from the defence: the contract is played
	// without its whists, so its result is zero whatever the declarer takes. Pricing the
	// pass as a whist would value a deal the bot never plays.
	if !opt.OwnWhist {
		return 0, false
	}
	bidder, contract := simLastBid(auction)
	if bidder < 0 || contract == nil || bidder == v.Seat {
		return 0, false
	}
	e := newSimEvaluator(v, seed^0xdefe)
	e.endgame = opt.Endgame
	me := v.Seat
	mine := simMask(v.Hand)
	at := -1
	for i, seat := range e.active {
		if seat == me {
			at = i
		}
	}
	if at < 0 {
		return 0, false
	}
	// The seats that still speak: those after us in the bidding order, then those before us.
	later := append(append([]int{}, e.active[at+1:]...), e.active[:at]...)
	total, weight := 0.0, 0.0
	for s := 0; s < opt.Samples; s++ {
		if ctx.Err() != nil {
			return 0, false
		}
		u := e.unknown(mine)
		hands := e.seats(me, mine, simMask(u[0:10]), simMask(u[10:20]))
		w := simAuctionWeight(opt, hands, auction, me)
		c, declarer := *contract, bidder
		for _, seat := range later {
			hand := simCards(hands[seat])
			if !simWouldBid(opt, hand, simBidFloor(opt, v)) {
				continue
			}
			strength, trump := simHandStrength(opt, hand)
			level := max(c.Level+1, int(math.Ceil(strength+simBidNeed-6)))
			level = min(level, 10)
			if level <= c.Level {
				continue
			}
			c, declarer = Contract{Level: level, Suit: trump}, seat
		}
		taken := e.playout(hands, c, declarer)
		total += w * e.score(c, declarer, taken, simBothWhist)[me]
		weight += w
	}
	if weight <= 0 {
		return 0, false
	}
	return total / weight, true
}