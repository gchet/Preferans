package game

import (
	"context"
	"math"
	"math/bits"
	"math/rand"
	"sort"
)

// Simulation-based decisions of the local bot. Bidding, the discard with the final
// contract, and (for experiments) the whist decision are estimated by playing
// sampled deals out with the search engine's rollout heuristic and scoring them
// with the application's real scorer. Everything here uses the player-visible
// View only; hidden hands are sampled, never read.

// SimOptions holds the parameters of the simulation-based decisions.
type SimOptions struct {
	Samples   int     // sampled deals per decision
	Margin    float64 // bid only when the best contract beats passing by this many points
	PassValue float64 // value of passing (the expected result of an all-pass deal)
	TopK      int     // discard candidates evaluated by simulation
	WhistMin  float64 // whist when its value beats passing by this many points
	// Belief makes sampled declarer hands count the more, the closer their own
	// handTricks estimate is to the contract level the declarer actually bid
	// (a gaussian with this sigma; zero samples hands uniformly). BeliefShift moves
	// the centre: the expected estimate is level+BeliefShift.
	Belief      float64
	BeliefShift float64
	// PartnerPass makes the first defender assume that the other defender passes
	// (what a bot does against humans); by default it assumes the partner whists.
	PartnerPass bool
	// SecondPass makes the second defender balance a dark second whist against leaving
	// the partner as the only whister when the partner has already whisted. The partner
	// then chooses open or closed defence alone, and in play the single whister controls
	// both hands when open. A second whist turns the defence dark, where the two defenders
	// cannot coordinate their leads; on recorded deals this let declarers make contracts
	// the double-dummy analysis sees as settable, while the open single whister converted
	// most of the same sets. SecondSet prices that coordination: the second whist must
	// beat the pass by SecondSet points for each unit of probability that the sampled
	// declarer goes down. A strong hand still whists (its own tricks are paid in full
	// instead of being split), while a high chance of a set gives way to the open
	// defence. False disables the rule and restores the plain simulation comparison.
	SecondPass bool
	// SecondSet is the value, in points, of the open single-whister defence when the
	// sampled declarer is certainly set (see SecondPass). It is scaled by the share of
	// samples where the declarer fails to take the contract.
	SecondSet float64
	// Endgame, when positive, plays the sampled deal out exactly (perfect play of
	// all three hands as the sample shows them) once this many cards or fewer
	// remain, instead of with the rollout heuristic to the end.
	Endgame int
	// PassAces scales a penalty for passing with strong hands: an all-pass deal costs a hand
	// with several aces much more than a weak one (it takes many tricks), so passing is not
	// worth zero. The value of passing is lowered by PassAces times simPassPenalty[aces].
	PassAces float64
	// PassSim, when positive, values passing by simulating the all-pass deal of the concrete
	// hand (see bot_pass.go) instead of the table by aces: 1 is fully simulated, a fraction
	// blends it with PassValue. PassSimShift moves the tricks threshold at which a bidder
	// still to speak is assumed to bid (and so not to leave an all-pass deal).
	PassSim      float64
	PassSimShift float64
	// LevelBias is added to the simulated value of a contract of level 6 to 10 (index
	// level-6): the calibration found by comparing the simulation with real results.
	LevelBias [5]float64
	// Escape, when set, lets a contract of level 6 or 7 be valued no worse than the "without
	// three" exit the rules offer: the declarer may give the hand up after the talon instead of
	// playing it. Without it a hopeless hand is priced as if it had to be played to the end.
	Escape bool
	// DefendSim, when positive, values passing by simulating the defence of the contract
	// somebody has bid already (simDefendValue) instead of PassValue. It needs the auction
	// history and only covers three-player deals; zero keeps the old estimate.
	//
	// OwnWhist says whether the defence the value describes is a whist: a bot that passes on
	// whists scores nothing from defending, so the defence value would price a deal it never
	// plays, and DefendSim is ignored (the pass is worth PassValue, zero by default). The
	// application sets this from the host's setting; the lab sets it with ownwhist=1.
	OwnWhist bool
	// OwnChoice, when set, lets a defender take "own" (half) on the defend or option
	// stage and makes the first defender on the return stage compare a whist with leaving
	// the own to the partner. The lab sets it with own=1; the application leaves it off.
	OwnChoice bool
	// OwnRisk is how many standard deviations of the sampled whist result the own must
	// beat: a whist is chosen only when mean - OwnRisk*sigma is above the own value, so
	// an uncertain whist (a wide spread, no sure trick) gives way to the guaranteed own.
	OwnRisk float64
	// WhistVsZero decides a plain whist by the sign of the whist's own expected result, not by
	// its difference from the pass. The pass is not worth zero (the scorer is relative), so this is
	// kept only for the lab, to measure what the comparison with the pass is worth (whistzero=1).
	WhistVsZero bool
	// FirstMin is an extra margin, in points, that the first defender (the one who leads) must
	// clear to whist on the defend stage: he opens blind, without the partner's card to go by.
	FirstMin float64
	// NoHalfPass makes the plain whist of OwnChoice (no half to take) beat the pass by the margin
	// instead of beating zero. RetPass does the same for the return after a half.
	NoHalfPass, RetPass bool
	// WhistEndgame, when positive, plays the sampled deals of the whist decision out exactly once
	// that many cards are left (30 is the whole deal); it replaces Endgame for this decision only.
	WhistEndgame int
	// PartnerTricks, when positive, makes a partner who has not answered yet whist in a sample
	// only if handTricks of his sampled hand reaches it, instead of always whisting.
	PartnerTricks float64
	DefendSim     float64
	// UseEval takes every trick estimate of the bidding model from the trained hand evaluator
	// (eval10) instead of handTricks. The lab sets it with eval10=1; the application leaves it
	// off until a measurement shows the evaluator is better. EvalBid and EvalDiscard take the
	// estimate from the evaluator on one side only, to find where it helps and where it hurts.
	UseEval     bool
	EvalBid     bool
	EvalDiscard bool
	// EvalCalibrate puts the evaluator's estimate back on the handTricks scale, on which every
	// threshold and the discard deficit were tuned. The map is monotone, so it changes no
	// ordering; it only restores the meaning of the constants around the estimate.
	EvalCalibrate bool
	// PassFallback restores the behaviour before the pass was left to the simulation: when the
	// best contract does not beat the price of passing, the command goes back to the heuristic
	// bidder instead of passing. The lab sets it with passfallback=1 to measure what the
	// simulation's own pass decision is worth; the application never sets it.
	PassFallback bool
	// BidSigma is the width in tricks of the model that says how likely the calls of the
	// other seats were for their sampled hands (see simAuctionWeight): the sample is then
	// weighted by that likelihood instead of being taken at face value. Zero ignores the
	// auction and draws the deals uniformly.
	BidSigma float64
	// PassExitStreak makes the pass-value model respect the rule that after a raspasy only a
	// bid of PassExit or higher (a misere too) can interrupt it: a later seat that would open
	// at six is then assumed to pass, because six is no longer legal. Without it the model
	// assumes the plain six-level bar and so overestimates the chance that somebody will take
	// the deal away, which makes passing look cheaper than it is after a raspasy.
	//
	// Measured in sessions of 200 deals at the application's bidding settings: it changes 4 to
	// 7 auctions of 200 and is worth -0.30 +- 0.28 points a deal, so it is not used. The high
	// all-pass rate after a raspasy is the rule itself (only a seven can enter), not the model.
	PassExitStreak bool
	// PassRisk values a plain pass into a dearer-than-base raspasy by this quantile of the
	// sampled results instead of their mean (0 keeps the mean; 0.1 is the tenth percentile).
	// The mean is the right value for a raspasy at the base price, but the sampled playouts
	// are the rollout heuristic, which lets a hand with nothing to discard keep its tricks;
	// the table search of all three seats then makes exactly that hand take seven or more.
	// On the deals that cost that much the sampled mean is therefore far too kind, and at a
	// doubled or quadrupled price the loss it hides is what makes a pass look cheaper than the
	// "without three" exit. The quantile is the price of that tail, and it is only paid where
	// the rules make the tail expensive (a later raspasy), not on the first one.
	PassRisk float64
	// PassRiskMinStreak is the lowest pass streak at which PassRisk applies. 1, the default,
	// is the second raspasy in a row (the doubled price); 2 is the third (the quadrupled one).
	PassRiskMinStreak int
	// BidRisk is how aggressively the auction is played, at every raspasy price: the pass is
	// valued this share of the way from the mean of the sampled all-pass deals to their 5th
	// percentile (0 the mean, 1 the tail). A hand whose raspasy is likely to hurt is then bid
	// on rather than passed. The host sets it from the settings (default 0.05).
	BidRisk float64
}

// simPassPenalty is the extra loss, in points, of passing with this many aces: the mean
// real result of passing in the bid audit was about -0.6, -0.5, -1.7, -2.9, -9.3 points
// for 0 to 4 aces; the first two are left at the baseline, the others are taken at a
// careful fraction of the measured loss.
var simPassPenalty = [5]float64{0, 0, 1.0, 2.5, 6}

// simDiscardTopK is the number of discard-and-contract candidates valued by simulation.
// The heuristic pre-ranking gives a whole trump suit the same estimate for many discards
// (a length bonus depends only on the suit), so a small global cut can leave one suit
// unrepresented: in deal 69a5abd4 (round 6) the best 6♣ hand was 22nd by handTricks and
// was cut off by 12, and the bot declared 6♦ with three tricks instead of six.
const simDiscardTopK = 64

// DefaultSimOptions returns the parameters that the lab found to be a plateau.
func DefaultSimOptions() SimOptions {
	return SimOptions{Samples: 60, Margin: 0, PassValue: 0, TopK: simDiscardTopK, WhistMin: 0, OwnRisk: 1, SecondPass: true, SecondSet: 1}
}

// simTricks is the trick estimate the bidding model works with: the trained evaluator when the
// options ask for it and its weights are usable, handTricks otherwise. Both are in tricks, so
// the thresholds calibrated on handTricks keep their meaning.
func simTricks(opt *SimOptions, bidSide bool, hand []Card, trump int) float64 {
	if opt.UseEval || (bidSide && opt.EvalBid) || (!bidSide && opt.EvalDiscard) {
		if value, ok := eval10Tricks(hand, trump); ok {
			if opt.EvalCalibrate {
				return 0.611*value + 1.707
			}
			return value
		}
	}
	return handTricks(hand, trump)
}

// simPoints converts one ResultNumerators entry to points. The numerators have the
// player count as their common denominator and count pool points in tens.
func simPoints(numerator, players int) float64 {
	return float64(numerator) / float64(10*players)
}

// simEscapePoints is what the "without three" exit costs: three tricks to the mountain and no
// whists, which the rules allow at levels six and seven only. It is the floor of such a
// contract, because the declarer may give the hand up after the talon instead of playing it.
func simEscapePoints(level, players int) float64 {
	if (level != 6 && level != 7) || players < 2 {
		return 0
	}
	mountain := 3 * 4 * (level - 5)
	return -float64(mountain*(players-1)) / float64(players)
}

type simScoreKey struct {
	contract Contract
	declarer int
	taken    [4]int8
	defence  [4]int8
}

// simEvaluator scores and plays out sampled deals for one decision.
type simEvaluator struct {
	v      View
	n      int
	active [3]int
	rng    *rand.Rand
	cache  map[simScoreKey][4]float64
	// endgame is SimOptions.Endgame of the decision being evaluated.
	endgame int
}

func newSimEvaluator(v View, seed int64) *simEvaluator {
	e := &simEvaluator{v: v, n: len(v.Players), rng: rand.New(rand.NewSource(seed)), cache: map[simScoreKey][4]float64{}}
	at := 0
	for offset := 1; offset <= e.n; offset++ {
		seat := (v.Dealer + offset) % e.n
		if e.n == 4 && seat == v.Dealer {
			continue
		}
		e.active[at] = seat
		at++
	}
	return e
}

// score returns every seat's points for a played deal.
func (e *simEvaluator) score(c Contract, declarer int, taken [4]int, defence [4]int) [4]float64 {
	key := simScoreKey{contract: c, declarer: declarer}
	for i := 0; i < 4; i++ {
		key.taken[i], key.defence[i] = int8(taken[i]), int8(defence[i])
	}
	if r, ok := e.cache[key]; ok {
		return r
	}
	n := e.n
	v := e.v
	s := &State{Players: make([]Player, n), Rules: &v.Rules, Target: v.Target, Stage: "play",
		Contract: &c, Declarer: declarer, Dealer: v.Dealer, PassPrice: v.PassPrice, TrickNo: 10,
		Taken: append([]int(nil), taken[:n]...), Defence: append([]int(nil), defence[:n]...),
		Pool: make([]int, n), Mountain: make([]int, n), Whists: matrix(n)}
	for _, seat := range e.active {
		if seat != declarer {
			s.Defenders = append(s.Defenders, seat)
		}
	}
	s.score()
	var r [4]float64
	for i, value := range s.ResultNumerators() {
		r[i] = simPoints(value, n)
	}
	e.cache[key] = r
	return r
}

// playout plays a deal to the end with the rollout heuristic for every seat and
// returns the tricks taken by each seat. Play starts with the first active seat
// after the dealer, exactly as the engine does.
func (e *simEvaluator) playout(hands [4]uint32, c Contract, declarer int) [4]int {
	p := searchPosition{dealer: -1, declarer: declarer, turn: e.active[0], contract: c, active: e.active, hands: hands}
	if e.n == 4 {
		p.dealer = e.v.Dealer
	}
	for p.trickNo < 10 {
		if e.endgame > 0 && p.remaining() <= e.endgame {
			return solveTricks(p)
		}
		moves := p.legal()
		if moves == 0 {
			break
		}
		p.play(p.rolloutCard(moves, e.rng))
	}
	return p.taken
}

// solveTricks plays a sampled deal out with perfect play: the declarer maximises
// the declarer's tricks, the defenders (who share one aim) minimise them. It
// returns the tricks every seat takes on the best line.
func solveTricks(p searchPosition) [4]int {
	if p.trickNo == 10 {
		return p.taken
	}
	moves := p.reduceMoves(p.legal(), nil)
	if moves == 0 {
		return p.taken
	}
	var best [4]int
	bestValue := 0
	first := true
	for moves != 0 {
		card := Card(bits.TrailingZeros32(moves))
		moves &^= uint32(1) << card
		next := p
		next.play(card)
		result := solveTricks(next)
		value := result[p.declarer]
		if p.turn != p.declarer {
			value = -value
		}
		if first || value > bestValue {
			best, bestValue, first = result, value, false
		}
	}
	return best
}

func simMask(cards []Card) uint32 {
	var m uint32
	for _, c := range cards {
		m |= uint32(1) << c
	}
	return m
}

// unknown lists the cards that are not in the given mask, shuffled.
func (e *simEvaluator) unknown(known uint32) []Card {
	var out []Card
	for c := 0; c < 32; c++ {
		if known&(uint32(1)<<c) == 0 {
			out = append(out, Card(c))
		}
	}
	e.rng.Shuffle(len(out), func(i, j int) { out[i], out[j] = out[j], out[i] })
	return out
}

// simSeats puts the given hands at the non-self active seats in play order.
func (e *simEvaluator) seats(self int, selfHand uint32, others ...uint32) [4]uint32 {
	var hands [4]uint32
	hands[self] = selfHand
	at := 0
	for _, seat := range e.active {
		if seat != self {
			hands[seat] = others[at]
			at++
		}
	}
	return hands
}

// bestDiscard drops the two cards of a 12-card hand that leave the best handTricks
// estimate for the trump.
func bestDiscard(hand []Card, trump int) uint32 {
	best, bi, bj := math.Inf(-1), 0, 1
	rest := make([]Card, 0, len(hand)-2)
	for i := 0; i < len(hand); i++ {
		for j := i + 1; j < len(hand); j++ {
			rest = rest[:0]
			for k, c := range hand {
				if k != i && k != j {
					rest = append(rest, c)
				}
			}
			if value := handTricks(rest, trump); value > best {
				best, bi, bj = value, i, j
			}
		}
	}
	var mask uint32
	for k, c := range hand {
		if k != bi && k != bj {
			mask |= uint32(1) << c
		}
	}
	return mask
}

var simBothWhist = [4]int{2, 2, 2, 2}

func simCards(mask uint32) []Card {
	var out []Card
	for c := 0; c < 32; c++ {
		if mask&(uint32(1)<<c) != 0 {
			out = append(out, Card(c))
		}
	}
	return out
}

// simBeliefWeight says how plausible a declarer's final hand is, given that the
// declarer bid this contract: bidders bid roughly what their hand is worth, so a
// hand far weaker (or far stronger) than the contract is unlikely.
func simBeliefWeight(opt *SimOptions, hand []Card, c Contract) float64 {
	if opt.Belief <= 0 || c.Suit < 0 || c.Suit > 4 {
		return 1
	}
	d := simTricks(opt, true, hand, c.Suit) - (float64(c.Level) + opt.BeliefShift)
	return math.Exp(-d * d / (2 * opt.Belief * opt.Belief))
}

// SimBotCommand is the application's entry point: it decides bidding and the
// discard with the final contract by simulation. The bool is false when the
// stage is not covered (misere keeps the application's rules), when the context
// ends first, or when simulation has nothing better than the default bot; the
// caller then uses BotCommand. The int is the number of samples evaluated. Bots
// always decide the whist themselves (simBotCommand); the defence stage never passes
// by rule.
func SimBotCommand(ctx context.Context, situation BotSituation, seed int64, samples int) (Command, int, bool) {
	return simBotCommand(ctx, situation, SearchOptions{Seed: seed, SimSamples: samples})
}

// simBotCommand is SimBotCommand for the options of a decision: SimSamples sampled deals,
// OwnWhist, and the inference weights the application asks for.
func simBotCommand(ctx context.Context, situation BotSituation, options SearchOptions) (Command, int, bool) {
	v := situation.View
	seed, ownWhist := options.Seed, options.OwnWhist
	opt := DefaultSimOptions()
	opt.DefendSim, opt.BidSigma, opt.OwnWhist = options.DefendSim, options.BidSigma, ownWhist
	opt.UseEval, opt.EvalCalibrate = options.UseEval, options.EvalCalibrate
	opt.PassExitStreak = options.PassExitStreak
	opt.PassRisk = options.PassRisk
	opt.PassRiskMinStreak = options.PassRiskMinStreak
	opt.BidRisk = options.BidRisk
	// Passing is valued by simulating the all-pass deal of the concrete hand instead of the
	// table by aces (the table was worth +0.095 points a deal over a bare pass; the simulation
	// with the level calibration below beat the table by +0.192 +- 0.074 points a deal over
	// 1000 deals, botlab eval passsim-bias).
	opt.PassSim = 1
	// A hand that cannot make a six or a seven can be given up for three tricks instead of
	// played: the escape is the floor of those contracts and, on dearer raspasy, the reason to
	// take one at all.
	opt.Escape = options.Escape
	// The simulation values a contract as if both defenders whisted. Against bots that pass on
	// whists it undervalues contracts of level 8 and above by about six points (audits
	// bid-strong1 and bid-strong2 of 300 strong hands each: +6.65 and +5.96 at level 8; +3.03 at
	// level 9 from seven options), and adding 6 and 3 gained +0.345 +- 0.062 points per strong
	// hand on hands that did not take part in the fitting. Levels 6, 7 and 10 stay as simulated:
	// their fits were not stable. Against bots that whist the simulation is right (audit
	// bid-whist1: -0.06 +- 0.25 at level 8) and the same biases lose 0.548 +- 0.086 points per
	// strong hand, so they are used only when the bots pass.
	if !ownWhist {
		opt.LevelBias[2] = 6
		opt.LevelBias[3] = 3
	}
	if options.SimSamples > 0 {
		opt.Samples = options.SimSamples
	}
	var command Command
	var ok bool
	switch v.Stage {
	case "auction":
		command, ok = simBid(ctx, &opt, v, situation.Auction, seed)
	case "discard":
		command, ok = simDiscard(ctx, &opt, v, seed)
	}
	if !ok || ctx.Err() != nil {
		return Command{}, 0, false
	}
	return command, opt.Samples, true
}

// SimWhistCommand decides whist or pass in the defence stage by simulation. The
// sampled declarer hands are weighted by how well they fit the contract. The lab
// found this about as good as always passing, and an audit of the decisions found the
// model rather over- than under-whistling, so the application always uses it. The
// bool is false when the stage is not covered or the context ends; the caller then
// passes.
func SimWhistCommand(ctx context.Context, v View, seed int64, samples int) (Command, int, bool) {
	return simWhistCommand(ctx, v, seed, samples, false)
}

// simWhistCommand is SimWhistCommand with the half whist: ownChoice lets a second defender
// take it on the defend stage and decides the first defender's return (see SimOptions.OwnChoice).
func simWhistCommand(ctx context.Context, v View, seed int64, samples int, ownChoice bool) (Command, int, bool) {
	opt := DefaultSimOptions()
	opt.OwnChoice = ownChoice
	// The plain whist and the return have to beat the pass, not zero.
	opt.NoHalfPass, opt.RetPass = ownChoice, ownChoice
	if ownChoice {
		// no spread is subtracted from the whist: with it the bot all but stopped whisting
		opt.OwnRisk = 0
	}
	opt.Samples = 100
	opt.Belief = 0.7
	if samples > opt.Samples {
		opt.Samples = samples
	}
	command, ok := simWhist(ctx, &opt, v, seed)
	if !ok || ctx.Err() != nil {
		return Command{}, 0, false
	}
	return command, opt.Samples, true
}

// simRanked is an ordinary contract with its simulated expected result in points.
type simRanked struct {
	Contract Contract
	Value    float64
}

// simBidRanking values every ordinary contract the bidder may bid, best first. The bool is
// false when the stage is not covered or the context ends first. The auction history weighs
// the sampled deals: a deal in which the seats that passed hold strong hands and the seat
// that bid holds a weak one is not what the bidding says, so it counts for less.
func simBidRanking(ctx context.Context, opt *SimOptions, v View, auction []AuctionCall, seed int64) ([]simRanked, bool) {
	if v.Stage != "auction" || len(v.Hand) != 10 {
		return nil, false
	}
	e := newSimEvaluator(v, seed)
	e.endgame = opt.Endgame
	me := v.Seat
	mine := simMask(v.Hand)
	// tricks[sample][suit][noTalon] for the bidder
	type tricks [5][2][4]int
	samples := make([]tricks, 0, opt.Samples)
	weights := make([]float64, 0, opt.Samples)
	for s := 0; s < opt.Samples; s++ {
		if ctx.Err() != nil {
			return nil, false
		}
		u := e.unknown(mine)
		talon, a, b := u[0:2], u[2:12], u[12:22]
		var t tricks
		for suit := 0; suit < 5; suit++ {
			for noTalon := 0; noTalon < 2; noTalon++ {
				hand := mine
				if noTalon == 0 {
					hand = bestDiscard(append(append([]Card(nil), v.Hand...), talon...), suit)
				}
				hands := e.seats(me, hand, simMask(a), simMask(b))
				t[suit][noTalon] = e.playout(hands, Contract{Level: 6, Suit: suit, NoTalon: noTalon == 1}, me)
			}
		}
		samples = append(samples, t)
		weights = append(weights, simAuctionWeight(opt, e.seats(me, mine, simMask(a), simMask(b)), auction, me))
	}
	value := func(contract Contract, suit int) float64 {
		noTalon := 0
		if contract.NoTalon {
			noTalon = 1
		}
		cc := contract
		cc.Suit = suit
		total, weight := 0.0, 0.0
		// The defence here is a proxy objective, not the real table: with nobody whisting the
		// declarer's score is the same whether he takes six tricks or ten, so the simulated value
		// stops telling good contracts from bad ones (the lab measured it 0.350 +- 0.123 points a
		// deal worse than the whistling model). Whisting defenders keep the objective smooth, and
		// the level biases below calibrate it to opponents who pass.
		for i, t := range samples {
			total += weights[i] * e.score(cc, me, t[suit][noTalon], simBothWhist)[me]
			weight += weights[i]
		}
		if weight > 0 {
			return total / weight
		}
		// Everything the auction says is implausible: the plain average is better than nothing.
		for _, t := range samples {
			total += e.score(cc, me, t[suit][noTalon], simBothWhist)[me]
			weight++
		}
		if weight <= 0 {
			return math.Inf(-1)
		}
		return total / weight
	}
	var ranked []simRanked
	for _, contract := range v.Contracts {
		if contract.Misere {
			continue
		}
		val := math.Inf(-1)
		if contract.Suit >= 0 && contract.Suit <= 4 {
			val = value(contract, contract.Suit)
		} else {
			for suit := 0; suit < 5; suit++ {
				val = math.Max(val, value(contract, suit))
			}
		}
		if contract.Level >= 6 && contract.Level <= 10 {
			val += opt.LevelBias[contract.Level-6]
		}
		if opt.Escape {
			if escape := simEscapePoints(contract.Level, len(v.Players)); escape < 0 && val < escape {
				val = escape
			}
		}
		ranked = append(ranked, simRanked{Contract: contract, Value: val})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].Value > ranked[j].Value })
	return ranked, true
}

func simBid(ctx context.Context, opt *SimOptions, v View, auction []AuctionCall, seed int64) (Command, bool) {
	ranked, ok := simBidRanking(ctx, opt, v, auction, seed)
	if !ok || len(ranked) == 0 {
		return Command{}, false
	}
	pass := simPassBaseline(ctx, opt, v, auction, seed)
	if ranked[0].Value > pass+opt.Margin {
		chosen := stepBid(v.Contracts, ranked[0].Contract)
		return Command{Action: "bid", Contract: &chosen}, true
	} else if opt.PassFallback {
		return Command{}, false
	}
	// The simulation covers ordinary contracts only, so misere keeps the default bot's rule:
	// a hand with few holes goes for it. Everything else is a pass, not a fallback to the
	// heuristic bidder, which would bid the same hands the simulation has just valued.
	if misereRisk(v.Hand) < 1.6 {
		for _, contract := range v.Contracts {
			if contract.Misere {
				chosen := contract
				return Command{Action: "bid", Contract: &chosen}, true
			}
		}
	}
	for _, action := range v.Actions {
		if action == "pass" {
			return Command{Action: "pass"}, true
		}
	}
	return Command{}, false
}

// simDiscardOption is a discard (the cards at positions I and J of the 12-card hand) with the final contract and its simulated value.
type simDiscardOption struct {
	I, J     int
	Contract Contract
	Value    float64
}

// simDiscard chooses the discard and the final contract by simulation.
func simDiscard(ctx context.Context, opt *SimOptions, v View, seed int64) (Command, bool) {
	ranking, ok := simDiscardRanking(ctx, opt, v, seed)
	if !ok || len(ranking) == 0 {
		return Command{}, false
	}
	best := ranking[0]
	if opt.Escape {
		if escape := simEscapePoints(best.Contract.Level, len(v.Players)); escape < 0 && best.Value < escape {
			return Command{Action: "without-three"}, true
		}
	}
	contract := best.Contract
	return Command{Action: "declare", Contract: &contract, Cards: []Card{v.Hand[best.I], v.Hand[best.J]}}, true
}

// simDiscardRanking values the most promising discards with their final contracts, best first. The bool is false when the stage is not covered or the context ends first.
func simDiscardRanking(ctx context.Context, opt *SimOptions, v View, seed int64) ([]simDiscardOption, bool) {
	if v.Stage != "discard" || v.Bid == nil || v.Bid.Misere || len(v.Hand) != 12 {
		return nil, false
	}
	contracts := v.Contracts
	if len(contracts) == 0 {
		contracts = []Contract{*v.Bid}
	}
	type candidate struct {
		i, j     int
		contract Contract
		pre      float64
	}
	var cands []candidate
	for i := 0; i < len(v.Hand); i++ {
		for j := i + 1; j < len(v.Hand); j++ {
			if v.TalonShown && simMask([]Card{v.Hand[i], v.Hand[j]}) != simMask(v.Talon) {
				continue
			}
			hand := make([]Card, 0, 10)
			for k, card := range v.Hand {
				if k != i && k != j {
					hand = append(hand, card)
				}
			}
			for _, contract := range contracts {
				if contract.Misere || contract.Rank() < v.Bid.Rank() || contract.Suit < 0 || contract.Suit > 4 {
					continue
				}
				tricks := simTricks(opt, false, hand, contract.Suit)
				deficit := math.Max(0, float64(contract.Level)+0.25-tricks)
				cands = append(cands, candidate{i, j, contract, tricks + float64(contract.Level)*0.1 - deficit*4})
			}
		}
	}
	if len(cands) == 0 {
		return nil, false
	}
	sort.SliceStable(cands, func(a, b int) bool { return cands[a].pre > cands[b].pre })
	if len(cands) > opt.TopK {
		cands = cands[:opt.TopK]
	}
	e := newSimEvaluator(v, seed)
	e.endgame = opt.Endgame
	me := v.Seat
	mine := simMask(v.Hand)
	splits := make([][2]uint32, opt.Samples)
	for s := range splits {
		u := e.unknown(mine)
		splits[s] = [2]uint32{simMask(u[0:10]), simMask(u[10:20])}
	}
	type key struct {
		i, j, suit int
	}
	played := map[key][][4]int{}
	ranking := make([]simDiscardOption, 0, len(cands))
	for _, cand := range cands {
		if ctx.Err() != nil {
			return nil, false
		}
		k := key{cand.i, cand.j, cand.contract.Suit}
		results, ok := played[k]
		if !ok {
			var hand uint32
			for idx, card := range v.Hand {
				if idx != cand.i && idx != cand.j {
					hand |= uint32(1) << card
				}
			}
			for _, split := range splits {
				hands := e.seats(me, hand, split[0], split[1])
				results = append(results, e.playout(hands, Contract{Level: 6, Suit: cand.contract.Suit}, me))
			}
			played[k] = results
		}
		total := 0.0
		for _, taken := range results {
			total += e.score(cand.contract, me, taken, simBothWhist)[me]
		}
		ranking = append(ranking, simDiscardOption{I: cand.i, J: cand.j, Contract: cand.contract, Value: total / float64(len(results))})
	}
	sort.SliceStable(ranking, func(a, b int) bool { return ranking[a].Value > ranking[b].Value })
	return ranking, true
}

// simWhist decides whist or pass in the "defend" stage by simulation. The lab
// found no gain yet (the sampled hands ignore what the bidding revealed), so the
// application does not use it.
func simWhist(ctx context.Context, opt *SimOptions, v View, seed int64) (Command, bool) {
	if v.Contract == nil || v.Contract.Misere || len(v.Hand) != 10 {
		return Command{}, false
	}
	if v.Stage != "defend" && !opt.OwnChoice {
		return Command{}, false
	}
	canWhist, canPass := false, false
	for _, a := range v.Actions {
		canWhist = canWhist || a == "whist"
		canPass = canPass || a == "pass"
	}
	if !canWhist || !canPass {
		return Command{}, false
	}
	e := newSimEvaluator(v, seed)
	e.endgame = opt.Endgame
	if opt.WhistEndgame > 0 {
		e.endgame = opt.WhistEndgame
	}
	me, declarer := v.Seat, v.Declarer
	partner := -1
	for _, seat := range e.active {
		if seat != me && seat != declarer {
			partner = seat
		}
	}
	if partner < 0 || v.Contract.Suit < 0 || v.Contract.Suit > 4 {
		return Command{}, false
	}
	partnerWhisted := opt.SecondPass && v.Stage == "defend" && len(v.Defence) > partner && v.Defence[partner] == 2
	mine := simMask(v.Hand)
	partnerDefence := 2
	if v.Stage == "return" {
		partnerDefence = 3
	} else if opt.PartnerPass {
		partnerDefence = 1
	}
	if v.Stage != "return" && len(v.Defence) > partner && v.Defence[partner] == 1 {
		partnerDefence = 1
	} else if v.Stage != "return" && len(v.Defence) > partner && v.Defence[partner] == 2 {
		partnerDefence = 2
	}
	partnerOpen := v.Stage != "return" && !opt.PartnerPass && !(len(v.Defence) > partner && (v.Defence[partner] == 1 || v.Defence[partner] == 2))
	var whist, whistSq, pass, weight, setWeight float64
	for s := 0; s < opt.Samples; s++ {
		if ctx.Err() != nil {
			return Command{}, false
		}
		u := e.unknown(mine)
		var hands [4]uint32
		hands[me] = mine
		hands[partner] = simMask(u[0:10])
		hands[declarer] = simMask(u[10:20])
		w := simBeliefWeight(opt, simCards(hands[declarer]), *v.Contract)
		if w < 1e-6 {
			continue
		}
		taken := e.playout(hands, *v.Contract, declarer)
		if taken[declarer] < v.Contract.Level {
			setWeight += w
		}
		sampleDefence := partnerDefence
		if partnerOpen && opt.PartnerTricks > 0 && handTricks(simCards(hands[partner]), v.Contract.Suit) < opt.PartnerTricks {
			sampleDefence = 1
		}
		var def [4]int
		def[partner] = sampleDefence
		if v.Stage == "return" {
			// A whist cancels the partner's own, so the partner passes in the whist branch.
			def[partner] = 1
		}
		def[me] = 2
		x := e.score(*v.Contract, declarer, taken, def)[me]
		whist += w * x
		whistSq += w * x * x
		def[partner] = sampleDefence
		def[me] = 1
		pass += w * e.score(*v.Contract, declarer, taken, def)[me]
		weight += w
	}
	if weight == 0 {
		return Command{}, false
	}
	mean := whist / weight
	passMean := pass / weight
	coordination := 0.0
	if partnerWhisted {
		coordination = opt.SecondSet * setWeight / weight
	}
	margin := opt.WhistMin
	if v.Stage == "defend" && opt.FirstMin != 0 {
		for k := 1; k <= len(v.Players); k++ {
			seat := (declarer + k) % len(v.Players)
			active := false
			for _, a := range e.active {
				active = active || a == seat
			}
			if active {
				if seat == me {
					margin += opt.FirstMin
				}
				break
			}
		}
	}
	if opt.OwnChoice {
		variance := whistSq/weight - mean*mean
		if variance < 0 {
			variance = 0
		}
		edge := mean - opt.OwnRisk*math.Sqrt(variance)
		if v.Stage == "return" {
			// Re-whistle when the whist is worth it on the mean, even if it was passed
			// for lack of a sure opening lead: the pass did not mean "no whist".
			value := mean
			if opt.RetPass {
				value = mean - passMean
			}
			if value > opt.WhistMin {
				return Command{Action: "whist"}, true
			}
			return Command{Action: "pass"}, true
		}
		if hasAction(v, "half") {
			var def [4]int
			def[me], def[partner] = 3, 1
			own := e.score(*v.Contract, declarer, [4]int{}, def)[me]
			threshold := edge
			if v.Stage == "option" {
				// Re-whistling after the partner has whisted: the mean decides, not the
				// sure lead the first whist was held to.
				threshold = mean
			}
			if threshold > own+opt.WhistMin {
				return Command{Action: "whist"}, true
			}
			return Command{Action: "half"}, true
		}
		value := edge
		if opt.NoHalfPass {
			value = edge - passMean
		}
		value -= coordination
		if value > margin {
			return Command{Action: "whist"}, true
		}
		return Command{Action: "pass"}, true
	}
	if opt.WhistVsZero {
		if mean-coordination > opt.WhistMin {
			return Command{Action: "whist"}, true
		}
		return Command{Action: "pass"}, true
	}
	if (whist-pass)/weight-coordination > margin {
		return Command{Action: "whist"}, true
	}
	return Command{Action: "pass"}, true
}

var _ = bits.TrailingZeros32
