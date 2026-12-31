package game

import (
	"context"
	"math"
	"math/bits"
	"math/rand"
	"preferans/config"
	"time"
)

type SearchOptions struct {
	Samples    int
	ExactCards int
	Seed       int64
	// SimSamples enables simulation-based bidding and discard (SimBotCommand) with
	// this many sampled deals per decision; zero leaves those stages to BotCommand.
	SimSamples int
	// OwnWhist lets the bot decide whist or pass in the defence stage by simulation
	// instead of always passing.
	OwnWhist bool
	// OwnChoice lets the bot take the half whist (own) when the rules offer it and decide the
	// first defender's return after it, by the simulation (see SimOptions.OwnChoice). The lab
	// measured +0.157 +- 0.045 points a deal on three players and +0.111 +- 0.042 on four.
	OwnChoice bool
	// Belief and DiscardBeta weigh the sampled deals by how plausible the declarer's hand
	// and discard are (see searchSampler.weight): the width in tricks of the fit of the whole
	// hand to the contract, and how sharply the declarer is assumed to keep the stronger
	// hand. Zero leaves the deals equally likely.
	Belief      float64
	DiscardBeta float64
	// DefenceSigma, DefenceTricks and DefenceBidSigma weigh the hands of the hidden defenders by
	// their whist or pass and by their calls in the auction (see searchSampler.defenceWeight).
	// Zero sigmas leave the defenders' hands unweighted.
	DefenceSigma    float64
	DefenceTricks   float64
	DefenceBidSigma float64
	// DefendSim values passing by simulating the defence of the contract somebody has bid
	// already, instead of taking it for PassValue (see simDefendValue). BidSigma weighs the
	// deals sampled for bidding by how likely the other seats' calls were for their hands.
	// Both need the auction history, which the situation carries.
	DefendSim float64
	BidSigma  float64
	// Escape values a six or a seven no worse than the "without three" exit and lets the
	// declarer take that exit after the talon (see SimOptions.Escape).
	Escape bool
	// ClaimAll lets the declarer propose a claim of all remaining tricks when its own cards
	// make them unavoidable (see botClaimsAll), instead of playing the deal out. A refused
	// claim is not repeated in the same deal (State.ClaimRejected).
	ClaimAll bool
	// UseEval takes the strength estimate of the bidding model from the trained hand evaluator
	// (see eval10.go) instead of handTricks. EvalCalibrate puts its numbers on the handTricks
	// scale, which is what every threshold around the estimate was tuned on: the bare network is
	// worse than the heuristic because of the scale alone.
	UseEval       bool
	EvalCalibrate bool
	// PassExitStreak makes the pass-value model respect the pass-exit level after a raspasy
	// (see SimOptions.PassExitStreak).
	PassExitStreak bool
	// PassRisk values a pass into a dearer-than-base raspasy by a lower quantile of the
	// sampled results instead of their mean (see SimOptions.PassRisk).
	PassRisk float64
	// PassRiskMinStreak is the lowest pass streak at which PassRisk applies (1 = the second
	// raspasy in a row, 2 = the third).
	PassRiskMinStreak int
	// BidRisk is how aggressively the bot trades: the value of passing moves this share of the
	// way from the mean of the sampled all-pass deals to their tail (see SimOptions.BidRisk).
	BidRisk float64
	// Enumerate is the largest number of deals listed and all searched, when the unknown
	// cards allow so few; above Samples it lets the late game be solved over every deal.
	Enumerate int
	// LegacyTie restores the old choice between equally valued moves (always low, lead the
	// top), to measure the new one against it.
	LegacyTie bool
	// EarlyExit stops the card search as soon as a long run of sampled deals all prefer the
	// same move, instead of spending the whole time budget. It saves seconds on obvious
	// moves and changes nothing else in the search.
	EarlyExit bool
}
type SearchStats struct {
	Samples int
	Nodes   int
	Elapsed time.Duration
}

// claimUnavoidable tells whether a claim of all remaining tricks can be settled at once
// because the revealed declarer hand takes every trick that is left (handTakesRest). The
// bool is false when the claim is shorter than the rest or cannot be judged this way.
func claimUnavoidable(situation BotSituation) (bool, bool) {
	v := situation.View
	if v.Claim == nil || v.Contract == nil || v.Contract.Misere || v.AllPass || len(v.Trick) != 0 {
		return false, false
	}
	if *v.Claim != 10-v.TrickNo || v.Declarer < 0 || v.Declarer >= len(v.Players) {
		return false, false
	}
	sampler, ok := newSearchSampler(situation)
	if !ok {
		return false, false
	}
	hand := v.Players[v.Declarer].Cards
	if len(hand) != 10-v.TrickNo {
		return false, false
	}
	// Visible hands are not in the sampler's unknown set, but they can still beat the
	// declarer; include them or a claim would be accepted against a higher card.
	return handTakesRest(hand, *v.Contract, v.TrickNo, v.Trick, cardsOutside(v, sampler.unknown)), true
}

// hasAction tells whether the view lets the seat take this action now.
func hasAction(v View, action string) bool {
	for _, a := range v.Actions {
		if a == action {
			return true
		}
	}
	return false
}

// SearchBotCommand consumes a detached, player-visible snapshot only.
// Every candidate is evaluated on the same sampled deals. No hidden authoritative
// hands are accepted, and an inconsistent deal is rejected rather than relaxed.
func SearchBotCommand(ctx context.Context, situation BotSituation, options SearchOptions) (Command, SearchStats) {
	start := time.Now()
	stats := SearchStats{}
	v := situation.View
	if v.Claim != nil {
		if claim, ok := claimUnavoidable(situation); ok {
			stats.Elapsed = time.Since(start)
			if claim {
				return Command{ID: ID(), Seat: v.Seat, Round: v.Round, Revision: v.Revision, Action: "accept-claim"}, stats
			}
		}
		command, result := ClaimBotCommand(ctx, v)
		result.Elapsed = time.Since(start)
		return command, result
	}
	command := BotCommand(v)
	// The debug preset the host set for the bots before the deal (pass or misere) belongs to
	// the rule bot: the simulation would bid over the host's choice.
	if v.Stage == "auction" && v.DebugBots != "" && v.Players[v.Seat].Bot {
		return command, stats
	}
	// The simulated decisions are applied by the caller exactly like the rule bot's: the
	// engine accepts a command only with its own non-empty ID and the current revision, and
	// silently falls back to BotCommand otherwise.
	if options.OwnWhist && (v.Stage == "defend" || (options.OwnChoice && v.Stage == "return")) {
		if simulated, samples, ok := simWhistCommand(ctx, v, options.Seed, options.SimSamples, options.OwnChoice); ok {
			simulated.ID, simulated.Seat, simulated.Round, simulated.Revision = ID(), v.Seat, v.Round, v.Revision
			stats.Samples = samples
			stats.Elapsed = time.Since(start)
			return simulated, stats
		}
	}
	if v.Stage != "play" && options.SimSamples > 0 {
		if simulated, samples, ok := simBotCommand(ctx, situation, options); ok {
			simulated.ID, simulated.Seat, simulated.Round, simulated.Revision = ID(), v.Seat, v.Round, v.Revision
			stats.Samples = samples
			stats.Elapsed = time.Since(start)
			return simulated, stats
		}
	}
	if v.Stage != "play" || v.Claim != nil {
		return command, stats
	}
	if options.Samples <= 0 {
		options.Samples = 96
	}
	options.ExactCards = min(config.Interface.LocalBotExactCardsLimit, max(0, options.ExactCards))
	rng := rand.New(rand.NewSource(options.Seed))
	sampler, ok := newSearchSampler(situation)
	if !ok {
		return command, stats
	}
	if options.ClaimAll && !v.ClaimRejected && hasAction(v, "claim") {
		tricks, ok := 10-v.TrickNo, botClaimsAll(v, sampler.unknown)
		if !ok {
			tricks, ok = botClaimValue(ctx, v)
		}
		if ok {
			stats.Elapsed = time.Since(start)
			return Command{ID: ID(), Seat: v.Seat, Round: v.Round, Revision: v.Revision, Action: "claim", Tricks: tricks}, stats
		}
	}
	if len(v.Legal) < 2 {
		return command, stats
	}
	totals := make([]float64, len(v.Legal))
	search := searchEngine{ctx: ctx, options: options, rng: rng, view: v}
	defer search.release()
	// With few unknown cards the deals can be listed: every one is searched once and the
	// choice rests on the exact average instead of on a sample of it.
	all, weights, listed := sampler.enumerate(max(options.Samples, options.Enumerate), rng, options)
	// Plausibility weights are drawn with the deal, not over a pool built in advance: the
	// weighting is the expensive part of a sample, and building the whole pool before the
	// search began made an early exit pointless (the clock went on the pool, not the play).
	weighted := !listed && sampler.weighs(options)
	target := options.Samples
	if listed {
		target = len(all)
	}
	// The exit needs a clear lead, seen twice in a row: the best move's mean must be far
	// from the second's relative to how noisy both are. A close decision keeps the whole
	// budget however long that takes, and a short search keeps it too: the test itself
	// needs enough deals to say anything. A raspasy (pass) deal keeps it as well: with no
	// trump and no contract the exact number of tricks is what the whole result rests on,
	// and the measured cost of cutting that search short was higher than elsewhere.
	early := options.EarlyExit && !v.AllPass && target >= 64
	earlyFrom := max(24, min(64, target/8))
	leader := -1
	// The exit test looks at the plain sample values: the plausibility weights can be so
	// skewed that the effective sample size is tiny, and a test on them would never fire.
	var sums, squares []float64
	if early {
		sums = make([]float64, len(v.Legal))
		squares = make([]float64, len(v.Legal))
	}
	for stats.Samples < target && ctx.Err() == nil {
		var position searchPosition
		valid := true
		weight := 1.0
		if listed {
			position = all[stats.Samples]
			if weights != nil {
				weight = weights[stats.Samples]
			}
		} else if weighted {
			if position, weight, valid = sampler.sampleWeighted(rng, options); !valid {
				break
			}
		} else if position, valid = sampler.sample(rng); !valid {
			break
		}
		legal := position.legal()
		// Touching cards that no hand can separate give identical outcomes in this
		// sampled deal, so only one of them is searched and the value is shared.
		var rep [32]Card
		for card := range rep {
			rep[card] = Card(card)
		}
		position.reduceMoves(legal, &rep)
		values := make([]float64, len(v.Legal))
		var known [32]float64
		var done [32]bool
		complete := true
		for i, card := range v.Legal {
			if legal&(uint32(1)<<card) == 0 {
				complete = false
				break
			}
			r := rep[card]
			if !done[r] {
				p := position
				p.play(r)
				result, valid := search.rollout(p)
				if !valid {
					complete = false
					break
				}
				known[r], done[r] = search.objective(result, v.Seat), true
			}
			values[i] = known[r]
		}
		if !complete {
			break
		}
		for i, value := range values {
			totals[i] += weight * value
			if early {
				sums[i] += value
				squares[i] += value * value
			}
		}
		stats.Samples++
		if early && stats.Samples%8 == 0 && stats.Samples >= earlyFrom {
			n := float64(stats.Samples)
			best := 0
			for i := 1; i < len(sums); i++ {
				if sums[i] > sums[best] {
					best = i
				}
			}
			second := -1
			for i := 0; i < len(sums); i++ {
				if i != best && (second < 0 || sums[i] > sums[second]) {
					second = i
				}
			}
			if second >= 0 {
				mean := func(i int) float64 { return sums[i] / n }
				variance := func(i int) float64 {
					m := mean(i)
					return math.Max(0, squares[i]/n-m*m)
				}
				gap := mean(best) - mean(second)
				se := math.Sqrt((variance(best) + variance(second)) / n)
				// The weighted totals decide the move; the plain means only say that the
				// evidence is clear. The same move must have led at the previous check too.
				if gap > 0.05 && gap > 4*se {
					weightedBest := 0
					for i := 1; i < len(totals); i++ {
						if totals[i] > totals[weightedBest]+1e-9 {
							weightedBest = i
						}
					}
					if weightedBest == best && leader == best {
						break
					}
					leader = weightedBest
				}
			}
		}
	}
	if stats.Samples > 0 {
		order := choicePriorities(v.Legal, rng)
		best := 0
		for i := 1; i < len(totals); i++ {
			if totals[i] > totals[best]+1e-9 {
				best = i
			} else if math.Abs(totals[i]-totals[best]) < 1e-9 && searchPrefers(v, v.Legal[i], v.Legal[best], options.LegacyTie, &order) {
				best = i
			}
		}
		command.Cards = []Card{v.Legal[best]}
	}
	stats.Nodes = search.nodes
	stats.Elapsed = time.Since(start)
	return command, stats
}

type searchPosition struct {
	hands                           [4]uint32
	taken                           [4]int
	active                          [3]int
	dealer, declarer, turn, trickNo int
	trick                           [4]Play
	trickLen                        int
	talon                           [2]Card
	contract                        Contract
	allPass                         bool
}

func (p *searchPosition) next(seat int) int {
	for i, a := range p.active {
		if a == seat {
			return p.active[(i+1)%3]
		}
	}
	return p.active[0]
}
func (p *searchPosition) legal() uint32 {
	hand := p.hands[p.turn]
	if p.trickLen == 0 {
		return hand
	}
	follow := hand & (uint32(255) << (8 * p.trick[0].Card.Suit()))
	if follow != 0 {
		return follow
	}
	if !p.allPass && !p.contract.Misere && p.contract.Suit < 4 {
		trumps := hand & (uint32(255) << (8 * p.contract.Suit))
		if trumps != 0 {
			return trumps
		}
	}
	return hand
}
func (p *searchPosition) winner() int {
	best, winner := -1, -1
	lead := p.trick[0].Card.Suit()
	for _, play := range p.trick[:p.trickLen] {
		if play.Seat < 0 {
			continue
		}
		strength := -1
		if play.Card.Suit() == lead {
			strength = 10 + play.Card.Rank()
		}
		if !p.allPass && !p.contract.Misere && play.Card.Suit() == p.contract.Suit {
			strength = 30 + play.Card.Rank()
		}
		if winner < 0 || strength > best {
			best, winner = strength, play.Seat
		}
	}
	return winner
}
func (p *searchPosition) play(card Card) {
	p.hands[p.turn] &^= uint32(1) << card
	p.trick[p.trickLen] = Play{Seat: p.turn, Card: card}
	p.trickLen++
	required := 3
	if p.allPass && p.trickNo < 2 {
		required++
	}
	if p.trickLen < required {
		p.turn = p.next(p.turn)
		return
	}
	winner := p.winner()
	p.taken[winner]++
	p.trickNo++
	p.trickLen = 0
	p.turn = winner
	if p.allPass && p.trickNo <= 2 {
		p.turn = p.active[0]
	}
	if p.allPass && p.trickNo < 2 {
		seat := -1
		if p.dealer >= 0 {
			seat = p.dealer
		}
		p.trick[0] = Play{Seat: seat, Card: p.talon[p.trickNo]}
		p.trickLen = 1
	}
}
func (p *searchPosition) remaining() int {
	total := 0
	for _, hand := range p.hands {
		total += bits.OnesCount32(hand)
	}
	return total
}

type searchEngine struct {
	ctx     context.Context
	options SearchOptions
	rng     *rand.Rand
	view    View
	nodes   int
	cache   map[uint32][4]float64

	// Exact search state, see search_tt.go.
	tt       *transTable
	salt     uint32
	prepared bool
	opposed  bool
	uScalar  []float64
	vecByU   map[float64][4]float64
}

func (e *searchEngine) objective(scores [4]float64, seat int) float64 {
	if e.view.AllPass || seat == e.view.Declarer {
		return scores[seat]
	}
	if e.view.DealerWhist {
		return scores[e.view.Dealer]
	}
	total := 0.0
	for i := range e.view.Players {
		if i != e.view.Declarer && !(len(e.view.Players) == 4 && i == e.view.Dealer) {
			total += scores[i]
		}
	}
	return total
}
func (e *searchEngine) terminal(p searchPosition) [4]float64 {
	// Use the application's actual scorer, including whist agreements, all-pass,
	// dealer bonuses and talon penalties. This synthetic state is never persisted.
	v := e.view
	n := len(v.Players)
	s := &State{Players: make([]Player, n), Rules: &v.Rules, Target: v.Target, Stage: "play",
		Contract: &p.contract, Declarer: v.Declarer, Dealer: v.Dealer, AllPass: v.AllPass,
		PassPrice: v.PassPrice, TrickNo: 10, Taken: append([]int(nil), p.taken[:n]...),
		Defence: append([]int(nil), v.Defence...), HalfSeat: v.HalfSeat, TalonShown: v.TalonShown, DealerWhist: v.DealerWhist,
		Talon: append([]Card(nil), v.Talon...), Pool: make([]int, n), Mountain: make([]int, n), Whists: matrix(n)}
	for _, seat := range p.active {
		if seat != v.Declarer {
			s.Defenders = append(s.Defenders, seat)
		}
	}
	s.score()
	nums := s.ResultNumerators()
	var result [4]float64
	for i, value := range nums {
		result[i] = float64(value) / float64(n)
	}
	return result
}
func (e *searchEngine) rollout(p searchPosition) ([4]float64, bool) {
	for p.trickNo < 10 {
		e.nodes++
		if e.ctx.Err() != nil {
			return [4]float64{}, false
		}
		if p.remaining() <= e.options.ExactCards {
			return e.exact(p)
		}
		moves := p.legal()
		if moves == 0 {
			return [4]float64{}, false
		}
		card := p.rolloutCard(moves, e.rng)
		p.play(card)
	}
	return e.leaf(p), true
}
func (p *searchPosition) rolloutCard(moves uint32, rng *rand.Rand) Card {
	best := Card(bits.TrailingZeros32(moves))
	bestValue := math.Inf(-1)
	for moves != 0 {
		card := Card(bits.TrailingZeros32(moves))
		moves &^= uint32(1) << card
		rank := float64(card.Rank())
		value := -rank
		if !p.allPass {
			if p.contract.Misere {
				if p.turn == p.declarer {
					value = -rank
				} else {
					value = rank
				}
			} else if p.trickLen > 0 {
				currentWinner := p.winner()
				next := *p
				next.trick[next.trickLen] = Play{Seat: p.turn, Card: card}
				next.trickLen++
				winner := next.winner()
				sameTeam := func(a, b int) bool { return (a == p.declarer) == (b == p.declarer) }
				if winner == p.turn && !sameTeam(currentWinner, p.turn) {
					value = 20 - rank
				}
			} else {
				length := bits.OnesCount32(p.hands[p.turn] & (uint32(255) << (8 * card.Suit())))
				value = float64(length) + rank
				if card.Rank() == 7 {
					value += 12
				}
			}
		} else if p.trickLen > 0 {
			next := *p
			next.trick[next.trickLen] = Play{Seat: p.turn, Card: card}
			next.trickLen++
			if next.winner() != p.turn {
				value = 20 + rank
			}
		}
		value += rng.Float64() * 0.15
		if value > bestValue {
			bestValue, best = value, card
		}
	}
	return best
}

// trickBias breaks ties between equal real scores in favour of safer positions:
// the declarer prefers overtricks (a margin against sampling error) and, on a
// misere, fewer tricks. It is far smaller than any real score difference.
const trickBias = 0.01

// leaf is terminal() with a tie-breaking margin, memoised by the tricks taken:
// the real scorer only depends on them and is expensive to run per leaf.
func (e *searchEngine) leaf(p searchPosition) [4]float64 {
	key := uint32(p.taken[0]) | uint32(p.taken[1])<<4 | uint32(p.taken[2])<<8 | uint32(p.taken[3])<<12
	if result, ok := e.cache[key]; ok {
		return result
	}
	result := e.terminal(p)
	if !p.allPass {
		if p.contract.Misere {
			result[p.declarer] -= trickBias * float64(p.taken[p.declarer])
		} else {
			for _, seat := range p.active {
				result[seat] += trickBias * float64(p.taken[seat])
			}
		}
	}
	if e.cache == nil {
		e.cache = map[uint32][4]float64{}
	}
	e.cache[key] = result
	return result
}

// reduceMoves drops legal cards that are interchangeable with a lower legal card:
// two cards of one suit held by the mover with no other remaining card (in any
// hand or in the current trick) ranked between them always lead to the same
// result. rep, when given, maps every dropped card to the card kept instead.
func (p *searchPosition) reduceMoves(moves uint32, rep *[32]Card) uint32 {
	all := p.hands[p.active[0]] | p.hands[p.active[1]] | p.hands[p.active[2]]
	for i := 0; i < p.trickLen; i++ {
		all |= uint32(1) << p.trick[i].Card
	}
	if p.allPass && p.trickNo < 2 {
		all |= uint32(1)<<p.talon[0] | uint32(1)<<p.talon[1]
	}
	kept := moves
	for suit := 0; suit < 4; suit++ {
		shift := uint(8 * suit)
		mine := (moves >> shift) & 255
		if mine == 0 {
			continue
		}
		remaining := ((all >> shift) & 255) | mine
		prevMine := false
		anchor := Card(0)
		for rank := 0; rank < 8; rank++ {
			bit := uint32(1) << uint(rank)
			if remaining&bit == 0 {
				continue
			}
			card := Card(suit*8 + rank)
			if mine&bit == 0 {
				prevMine = false
				continue
			}
			if prevMine {
				kept &^= uint32(1) << uint(card)
				if rep != nil {
					rep[card] = anchor
				}
			} else {
				anchor = card
			}
			prevMine = true
		}
	}
	return kept
}

// touchingInHand says whether a and b are cards of one suit with no rank missing
// between them in the player's hand. Such cards are interchangeable: whatever is
// discarded or played from the run leaves the same cards relative to every other
// remaining card.
func touchingInHand(hand []Card, a, b Card) bool {
	if a == b || a.Suit() != b.Suit() {
		return false
	}
	lo, hi := a.Rank(), b.Rank()
	if lo > hi {
		lo, hi = hi, lo
	}
	var ranks uint8
	for _, card := range hand {
		if card.Suit() == a.Suit() {
			ranks |= 1 << card.Rank()
		}
	}
	if ranks&(1<<a.Rank()) == 0 || ranks&(1<<b.Rank()) == 0 {
		return false
	}
	for rank := lo + 1; rank < hi; rank++ {
		if ranks&(1<<rank) == 0 {
			return false
		}
	}
	return true
}

// choicePriorities draws a random order for the legal cards of one decision. It is
// used only between touching cards of one suit, which are interchangeable in play:
// choosing between them at random keeps the visible card from giving the rest of
// the run away, and gives every card of the run the same chance.
func choicePriorities(cards []Card, rng *rand.Rand) [32]uint64 {
	var order [32]uint64
	for _, card := range cards {
		if rng != nil {
			order[card] = rng.Uint64()
		} else {
			order[card] = rand.Uint64()
		}
	}
	return order
}

// searchPrefers says whether card a is the better choice than card b among moves that the
// search valued equally. The search treats every sampled deal as fully known, so many moves
// tie, and the tie is broken by habit:
//   - to win tricks (a contract, a defence): lead the top of a sequence, otherwise play low;
//   - to lose tricks (all-pass deals, and the declarer of a misere): lead the lowest card;
//     when following, prefer a card that does not take the trick, and the highest such card,
//     since the high cards are the danger later; when void, dump the highest card; when every
//     card takes the trick, play the lowest. Cards of one suit that touch in the hand (a run
//     with no gaps, such as 9-10-J-Q) are interchangeable when they also agree on taking the
//     trick, so between them the order is random.
func searchPrefers(v View, a, b Card, legacy bool, order *[32]uint64) bool {
	leading := len(v.Trick) == 0
	loseTricks := !legacy && (v.AllPass || (v.Contract != nil && v.Contract.Misere && v.Turn == v.Declarer))
	if !loseTricks {
		return (leading && a.Rank() > b.Rank()) || (!leading && a.Rank() < b.Rank())
	}
	randomBetween := func() bool { return order != nil && order[a] > order[b] }
	if leading {
		if touchingInHand(v.Hand, a, b) {
			return randomBetween()
		}
		return a.Rank() < b.Rank()
	}
	lead := v.Trick[0].Card.Suit()
	top := -1
	for _, play := range v.Trick {
		if play.Seat >= 0 && play.Card.Suit() == lead && play.Card.Rank() > top {
			top = play.Card.Rank()
		}
	}
	takes := func(card Card) bool { return card.Suit() == lead && card.Rank() > top }
	if takes(a) != takes(b) {
		return !takes(a)
	}
	if touchingInHand(v.Hand, a, b) {
		return randomBetween()
	}
	if takes(a) {
		return a.Rank() < b.Rank()
	}
	return a.Rank() > b.Rank()
}
