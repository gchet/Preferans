package game

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"preferans/config"
	"time"
)

// The lab runs whole deals without any UI so that bot policies can be compared
// phase by phase (bidding, discard, defence, card play). It is used by
// cmd/botlab; nothing here is reachable from the running application.

// LabSearch holds the card-play search settings of one policy.
type LabSearch struct {
	Samples, ExactCards, Msec int
	// Enumerate, Belief and DiscardBeta are the search options of the same names.
	Enumerate   int
	LegacyTie   bool
	EarlyExit   bool
	ClaimAll    bool
	Belief      float64
	DiscardBeta float64
	// DefenceSigma, DefenceTricks and DefenceBidSigma are the search options of the same names.
	DefenceSigma, DefenceTricks, DefenceBidSigma float64
}

// LabContext is what a hook may look at when it decides. State is the
// authoritative state: an honest policy uses View (and Situation) only, a
// deliberately omniscient "oracle" policy used to measure headroom may use State.
type LabContext struct {
	State     *State
	View      View
	Seat      int
	Seed      int64
	Situation func() BotSituation
}

// LabHook returns the command for a decision, or false to use the default bot.
// The runner fills in ID, Seat and Revision, so a hook only sets the action,
// contract and cards.
type LabHook func(c LabContext) (Command, bool)

// LabPolicy is one bot configuration. Phase hooks are optional.
type LabPolicy struct {
	Name    string
	Search  LabSearch
	Bid     LabHook // auction and no-talon contract declaration
	Discard LabHook // discard and contract choice
	Whist   LabHook // defence: whist, pass, half, return, dealer whist, open/closed
	Sim     LabSim
	// Observe, when set, sees every card-play decision with the command chosen for it.
	Observe func(c LabContext, chosen Command)
}

// DefaultLabSearch returns the application's current card-play settings.
func DefaultLabSearch() LabSearch {
	return LabSearch{
		Samples:     config.Interface.LocalBotSearchSamples,
		ExactCards:  config.Interface.LocalBotExactCards,
		Msec:        config.Interface.LocalBotSearchTimeMs,
		Enumerate:   config.Interface.LocalBotEnumerateLimit,
		Belief:      config.Interface.LocalBotBelief,
		DiscardBeta: config.Interface.LocalBotDiscardBeta,
	}
}

// labWhistFirst makes the first defender whist and leaves everything else to the
// default bot. It reproduces the harness of TestSelfPlayComparison, so that there
// is always a defence to play against.
func labWhistFirst(c LabContext) (Command, bool) {
	s := c.State
	if s.Stage == "defend" && len(s.Defenders) > 0 && s.Turn == s.Defenders[0] {
		return Command{Action: "whist"}, true
	}
	return Command{}, false
}

// labWhistAlways whists whenever whisting is a legal answer.
func labWhistAlways(c LabContext) (Command, bool) {
	for _, a := range c.View.Actions {
		if a == "whist" {
			return Command{Action: "whist"}, true
		}
	}
	return Command{}, false
}

// LabResult is the outcome of one deal. Nums are the application's result
// numerators for every seat (use Points for points).
type LabResult struct {
	Nums      []int
	Kind      string // pass, misere, contract or none
	Declarer  int
	Level     int
	Suit      int
	Taken     []int
	Calls     []AuctionCall // the auction of the deal, as it was called
	Hand      []Card        // the declarer's ten cards after the discard (empty for all-pass deals)
	Decisions int           // card-play decisions searched
	Escapes   int           // "without three" exits taken in the deal
	Claims    int           // claims proposed in the deal
	ClaimTricks int         // tricks left when the claim was proposed (0 if none)
	Whisters  int           // defenders who whisted the contract
	Err       error
}

// labPoints converts one ResultNumerators entry to points. The numerators have the
// player count as their common denominator and count pool points in tens.
func labPoints(numerator, players int) float64 {
	return simPoints(numerator, players)
}

// Points is the result of one seat in points.
func (r LabResult) Points(seat int) float64 { return labPoints(r.Nums[seat], len(r.Nums)) }

// LabPoints converts one ResultNumerators entry, or a difference of two of them, to points.
func LabPoints(numerator, players int) float64 { return labPoints(numerator, players) }

// labKind classifies a finished deal.
func labKind(s *State) string {
	switch {
	case s.AllPass:
		return "pass"
	case s.Contract == nil:
		return "none"
	case s.Contract.Misere:
		return "misere"
	}
	return "contract"
}

func (p LabPolicy) search(situation BotSituation, seed int64) Command {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(p.Search.Msec)*time.Millisecond)
	defer cancel()
	command, _ := SearchBotCommand(ctx, situation, SearchOptions{Samples: p.Search.Samples, ExactCards: p.Search.ExactCards, Seed: seed,
		LegacyTie: p.Search.LegacyTie, EarlyExit: p.Search.EarlyExit, ClaimAll: p.Search.ClaimAll, Enumerate: p.Search.Enumerate, Belief: p.Search.Belief, DiscardBeta: p.Search.DiscardBeta,
			DefenceSigma: p.Search.DefenceSigma, DefenceTricks: p.Search.DefenceTricks, DefenceBidSigma: p.Search.DefenceBidSigma})
	return command
}

// labDeck is the deal for a seed: the same shuffle as the tests use.
func labDeck(seed int64) []Card {
	r := rand.New(rand.NewSource(seed))
	d := make([]Card, 32)
	for i := range d {
		d[i] = Card(i)
	}
	r.Shuffle(32, func(i, j int) { d[i], d[j] = d[j], d[i] })
	return d
}

// PlayLabDeal plays one complete deal with a deck fixed by seed. policies has one
// entry per seat. Equal seeds and equal policies give equal deals.
func PlayLabDeal(players int, seed int64, policies []LabPolicy) LabResult {
	if len(policies) != players {
		return LabResult{Err: fmt.Errorf("need %d policies, got %d", players, len(policies))}
	}
	s, err := New(players, 30)
	if err != nil {
		return LabResult{Err: err}
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(labDeck(seed)); err != nil {
		return LabResult{Err: err}
	}
	return playLab(s, seed, policies)
}

// LabTable makes a table of bots and deals the first deal of a session.
func LabTable(players int, seed int64) (*State, error) {
	s, err := New(players, 30)
	if err != nil {
		return nil, err
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(labDeck(seed)); err != nil {
		return nil, err
	}
	return s, nil
}

// LabNextDeal deals the next deal of a session on the same table: the dealer passes on and
// the pool, the mountain and the pass streak carry over, as at a real table.
func LabNextDeal(s *State, seed int64) (*State, error) {
	if s.Stage != "round" {
		return nil, fmt.Errorf("deal %d: stage %s is not finished", seed, s.Stage)
	}
	s.Dealer = (s.Dealer + 1) % len(s.Players)
	if err := s.deal(labDeck(seed)); err != nil {
		return nil, err
	}
	return s, nil
}

// ResumeLabDeal plays a deal to the end from the given state, as PlayLabDeal does.
// The state is changed; clone it first when it must be reused.
func ResumeLabDeal(s *State, seed int64, policies []LabPolicy) LabResult {
	return playLab(s, seed, policies)
}

// ResumeLabDealState is ResumeLabDeal for a session: it also returns the finished state,
// which is a new clone, so that the next deal can be dealt from it.
func ResumeLabDealState(s *State, seed int64, policies []LabPolicy) (*State, LabResult) {
	return playLabState(s, seed, policies)
}

func playLab(s *State, seed int64, policies []LabPolicy) LabResult {
	_, r := playLabState(s, seed, policies)
	return r
}

// playLabState plays a deal to the end and returns the state it finished in, so a session can
// deal the next one from the same table: pool, mountain and the pass streak carry over.
func playLabState(s *State, seed int64, policies []LabPolicy) (*State, LabResult) {
	var decisions int64
	escapes, claims, claimTricks := 0, 0, 0
	var declarerHand []Card
	for step := 0; step < 600; step++ {
		if s.Stage == "play" && len(declarerHand) == 0 && s.Declarer >= 0 && s.Declarer < len(s.Hands) && len(s.Hands[s.Declarer]) == 10 {
			declarerHand = append([]Card(nil), s.Hands[s.Declarer]...)
		}
		switch s.Stage {
		case "auction", "contract", "discard", "defend", "option", "return", "mode", "play", "trick", "dealer-choice", "dealer-whist", "catch":
		default:
			r := LabResult{Nums: s.ResultNumerators(), Kind: labKind(s), Declarer: s.Declarer, Decisions: int(decisions), Taken: s.Taken,
				Calls: append([]AuctionCall(nil), s.Auction...), Hand: declarerHand,
				Escapes: escapes, Claims: claims, ClaimTricks: claimTricks, Whisters: whisterCount(s)}
			if s.Contract != nil {
				r.Level, r.Suit = s.Contract.Level, s.Contract.Suit
			}
			return s, r
		}
		var command Command
		if s.Stage == "trick" {
			command = Command{Seat: 0, Action: "collect"}
		} else {
			seat := s.Actor()
			v := s.View(seat)
			policy := policies[seat]
			state := s
			c := LabContext{State: state, View: v, Seat: seat, Seed: seed*1000 + decisions + 1,
				Situation: func() BotSituation { sit, _ := state.BotChoices(seat, nil); return sit }}
			var hook LabHook
			switch s.Stage {
			case "auction", "contract":
				hook = policy.Bid
			case "discard":
				hook = policy.Discard
			case "defend", "option", "return", "dealer-choice", "dealer-whist", "mode":
				hook = policy.Whist
			}
			chosen := false
			if hook != nil {
				command, chosen = hook(c)
			}
			if !chosen {
				// A pending claim is a real decision: let the seat judge it with the same
				// code the app uses instead of the rules bot, which always refuses.
				if s.Stage == "play" && (len(v.Legal) > 1 || v.Claim != nil) {
					decisions++
					command = policy.search(c.Situation(), seed*1000+decisions)
				} else {
					command = BotCommand(v)
				}
			}
			if policy.Observe != nil && s.Stage == "play" {
				policy.Observe(c, command)
			}
			command.Seat = seat
		}
		switch command.Action {
		case "without-three":
			escapes++
		case "claim":
			claims++
			claimTricks = 10 - s.TrickNo
		}
		command.ID = ID()
		command.Revision = s.Revision
		next, err := Apply(s, command, nil)
		if err != nil {
			return s, LabResult{Err: fmt.Errorf("deal %d, stage %s, action %s: %w", seed, s.Stage, command.Action, err)}
		}
		s = next
	}
	return s, LabResult{Err: fmt.Errorf("deal %d did not finish", seed)}
}

// ScoreForLab scores a finished deal built by hand (reference tables in botlab).
func ScoreForLab(s *State) { s.score() }

// whisterCount is the number of defenders who whisted the contract of the deal.
func whisterCount(s *State) int {
	count := 0
	for _, defence := range s.Defence {
		if defence == 2 {
			count++
		}
	}
	return count
}

// LabAuctionStart deals a deck and returns the state at the start of the auction. The
// first bidder holds deck[0:10]; with the default dealer that is seat 1.
func LabAuctionStart(players int, deck []Card) (*State, error) {
	s, err := New(players, 30)
	if err != nil {
		return nil, err
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(deck); err != nil {
		return nil, err
	}
	return s, nil
}

// LabFirstBidder is the seat that bids first in LabAuctionStart.
func LabFirstBidder(s *State) int { return s.Active()[0] }

// LabDeckWithHand returns a deck whose first ten cards are the given hand (the first
// bidder's) and the rest in the order the seed shuffles it.
func LabDeckWithHand(hand []Card, seed int64) []Card {
	have := map[Card]bool{}
	deck := make([]Card, 0, 32)
	for _, c := range hand {
		have[c] = true
		deck = append(deck, c)
	}
	var rest []Card
	for c := 0; c < 32; c++ {
		if !have[Card(c)] {
			rest = append(rest, Card(c))
		}
	}
	r := rand.New(rand.NewSource(seed))
	r.Shuffle(len(rest), func(i, j int) { rest[i], rest[j] = rest[j], rest[i] })
	return append(deck, rest...)
}

// PlayLabDeck plays one complete deal with the given deck.
func PlayLabDeck(players int, deck []Card, seed int64, policies []LabPolicy) LabResult {
	if len(policies) != players {
		return LabResult{Err: fmt.Errorf("need %d policies, got %d", players, len(policies))}
	}
	s, err := LabAuctionStart(players, deck)
	if err != nil {
		return LabResult{Err: err}
	}
	return playLab(s, seed, policies)
}

// LabBidOptions ranks by simulation the ordinary contracts the first bidder of the deck may
// bid, and returns the best top of them (the options a bid audit compares with passing).
func LabBidOptions(players int, deck []Card, seed int64, top, samples int) ([]Contract, error) {
	s, err := LabAuctionStart(players, deck)
	if err != nil {
		return nil, err
	}
	opt := DefaultSimOptions()
	if samples > 0 {
		opt.Samples = samples
	}
	ranked, ok := simBidRanking(context.Background(), &opt, s.View(LabFirstBidder(s)), s.Auction, seed)
	if !ok {
		return nil, fmt.Errorf("no ranking for the first bidder")
	}
	var out []Contract
	for i, r := range ranked {
		if i >= top {
			break
		}
		out = append(out, r.Contract)
	}
	return out, nil
}

// LabDeckForSeed is the deck PlayLabDeal uses for a seed.
func LabDeckForSeed(seed int64) []Card { return labDeck(seed) }

// LabEstimate is a contract with its simulated value for the first bidder.
type LabEstimate struct {
	Contract Contract
	Value    float64
}

// LabBidEstimates ranks the first bidder's contracts by simulation with the given options (the
// top best, with their simulated values, before any LevelBias) and returns the simulated value
// of passing that the bot would compare them with.
func LabBidEstimates(players int, deck []Card, seed int64, top int, opt LabSim) ([]LabEstimate, float64, error) {
	s, err := LabAuctionStart(players, deck)
	if err != nil {
		return nil, 0, err
	}
	v := s.View(LabFirstBidder(s))
	plain := opt
	plain.LevelBias = [5]float64{}
	ranked, ok := simBidRanking(context.Background(), &plain, v, s.Auction, seed)
	if !ok {
		return nil, 0, fmt.Errorf("no ranking for the first bidder")
	}
	var out []LabEstimate
	for i, r := range ranked {
		if i >= top {
			break
		}
		out = append(out, LabEstimate{r.Contract, r.Value})
	}
	return out, simPassBaseline(context.Background(), &opt, v, s.Auction, seed), nil
}

// LabHandTricks is the base bot's estimate of the tricks of the hand in its best suit (a
// no-talon estimate), used by the lab to pick strong hands for an audit.
func LabHandTricks(hand []Card) float64 {
	best := 0.0
	for suit := 0; suit <= 4; suit++ {
		best = math.Max(best, handTricks(hand, suit))
	}
	return best
}
