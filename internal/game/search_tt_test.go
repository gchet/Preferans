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

// TestExactSearchSharedTable checks the relative-rank key: one engine, and so one table,
// solves several sampled deals of the same decision in turn (as the bot does), and every
// answer must equal the plain minimax on that deal. Positions that differ only in the
// ranks already played share table entries here, so a key that confuses two positions
// shows up as a wrong value.
func TestExactSearchSharedTable(t *testing.T) {
	for _, c := range ttCases {
		s := searchTestDeal(t, c.n, c.contract)
		situation, _ := s.BotChoices(s.Actor(), nil)
		sampler, ok := newSearchSampler(situation)
		if !ok {
			t.Fatal("sampler")
		}
		rng := rand.New(rand.NewSource(int64(c.n)*13 + 5))
		e := &searchEngine{ctx: context.Background(), view: situation.View}
		for _, cards := range []int{15, 12} {
			for i := 0; i < 6; i++ {
				p, valid := sampler.sample(rng)
				if !valid {
					t.Fatal("sample")
				}
				for p.remaining() > cards {
					moves := p.legal()
					for k := rng.Intn(bits.OnesCount32(moves)); k > 0; k-- {
						moves &= moves - 1
					}
					p.play(Card(bits.TrailingZeros32(moves)))
				}
				got, ok := e.exact(p)
				if !ok {
					t.Fatal("search failed")
				}
				ref := &searchEngine{ctx: context.Background(), view: situation.View}
				want := referenceExact(ref, p)
				for seat := 0; seat < c.n; seat++ {
					if math.Abs(e.objective(got, seat)-ref.objective(want, seat)) > 1e-9 {
						t.Fatalf("n=%d contract=%+v cards=%d sample=%d seat=%d: got %v want %v", c.n, c.contract, cards, i, seat, got, want)
					}
				}
			}
		}
		e.release()
	}
}

// TestSamplerEnumerate checks that the listed deals are exactly the consistent ones: as
// many as the completion count says, all different, each dealing every unknown card once.
func TestSamplerEnumerate(t *testing.T) {
	checked := 0
	defer func() { t.Logf("%d decisions listed and checked", checked) }()
	for _, c := range ttCases {
		s := searchTestDeal(t, c.n, c.contract)
		rng := rand.New(rand.NewSource(int64(c.n) * 29))
		for s.Stage == "play" {
			situation, _ := s.BotChoices(s.Actor(), nil)
			sampler, ok := newSearchSampler(situation)
			if ok && s.TrickNo >= 5 {
				all, _, listed := sampler.enumerate(1<<20, rng, SearchOptions{})
				if listed {
					checked++
					want := sampler.completionCount(0, sampler.capacity)
					if len(sampler.talonSlots) == 2 {
						want *= 2
					}
					if float64(len(all)) != want {
						t.Fatalf("n=%d contract=%+v trick=%d: listed %d deals, count says %v", c.n, c.contract, s.TrickNo, len(all), want)
					}
					seen := map[[6]uint32]bool{}
					var unknown uint32
					for _, card := range sampler.unknown {
						unknown |= uint32(1) << card
					}
					for _, p := range all {
						key := [6]uint32{p.hands[0], p.hands[1], p.hands[2], p.hands[3], uint32(p.talon[0]), uint32(p.talon[1])}
						if seen[key] {
							t.Fatalf("n=%d contract=%+v trick=%d: a deal is listed twice", c.n, c.contract, s.TrickNo)
						}
						seen[key] = true
						var dealt uint32
						for seat := 0; seat < 4; seat++ {
							if dealt&(p.hands[seat]&unknown) != 0 {
								t.Fatalf("a card is dealt to two hands")
							}
							dealt |= p.hands[seat] & unknown
						}
					}
				}
			}
			legal := s.LegalCards()
			s = step(t, s, s.Actor(), "play", nil, legal[rng.Intn(len(legal))])
			if s.Stage == "trick" {
				s = step(t, s, 0, "collect", nil)
			}
		}
	}
}

// TestSamplerWeights checks the plausibility weights of the deals a defender samples: the
// discard weights over all the ways the twelve cards could have been split add up to one
// probability each (their mean is 1), the most valuable kept hand weighs most, and the
// fit of the whole hand to the contract is a gaussian in its gap to the bid.
func TestSamplerWeights(t *testing.T) {
	s := searchTestDeal(t, 3, &Contract{Level: 7, Suit: 3})
	defender := (s.Declarer + 1) % 3
	situation, _ := s.BotChoices(defender, nil)
	sampler, ok := newSearchSampler(situation)
	opt := SearchOptions{Belief: 0.7, DiscardBeta: 2}
	if !ok || !sampler.weighs(opt) {
		t.Fatal("the weights do not apply to a defender facing a hidden declarer")
	}
	rng := rand.New(rand.NewSource(17))
	declarer := sampler.base.declarer
	suit, level := sampler.base.contract.Suit, float64(sampler.base.contract.Level)
	for i := 0; i < 20; i++ {
		allocated, ok := sampler.sampleAlloc(rng)
		if !ok {
			t.Fatal("sample")
		}
		twelve := allocated[declarer] | allocated[5]
		cards := simCards(twelve)
		sum, best, bestTricks := 0.0, 0.0, -1.0
		pairs := 0
		for a := 0; a < len(cards); a++ {
			for b := a + 1; b < len(cards); b++ {
				split := allocated
				split[5] = uint32(1)<<cards[a] | uint32(1)<<cards[b]
				split[declarer] = twelve &^ split[5]
				w := sampler.weight(split, SearchOptions{DiscardBeta: 2})
				kept := handTricks(simCards(split[declarer]), suit)
				if kept > bestTricks {
					bestTricks, best = kept, w
				}
				if w <= 0 {
					t.Fatalf("a split has weight %v", w)
				}
				sum += w
				pairs++
			}
		}
		if mean := sum / float64(pairs); math.Abs(mean-1) > 1e-9 {
			t.Fatalf("discard weights over the %d splits average %v, want 1", pairs, mean)
		}
		for a := 0; a < len(cards); a++ {
			for b := a + 1; b < len(cards); b++ {
				split := allocated
				split[5] = uint32(1)<<cards[a] | uint32(1)<<cards[b]
				split[declarer] = twelve &^ split[5]
				if w := sampler.weight(split, SearchOptions{DiscardBeta: 2}); w > best+1e-9 && handTricks(simCards(split[declarer]), suit) < bestTricks-1e-9 {
					t.Fatalf("a split that keeps a weaker hand (%.3f tricks) weighs %v, more than the strongest hand's (%.3f tricks) %v; base hand %b played %b", handTricks(simCards(split[declarer]), suit), w, bestTricks, best, sampler.base.hands[declarer], sampler.playedBy[declarer])
				}
			}
		}
		gap := handTricks(simCards(allocated[declarer]), suit) - level
		if want := math.Exp(-gap * gap / (2 * 0.7 * 0.7)); math.Abs(sampler.weight(allocated, SearchOptions{Belief: 0.7})-want) > 1e-9 {
			t.Fatalf("fit weight %v, want %v", sampler.weight(allocated, SearchOptions{Belief: 0.7}), want)
		}
	}
	chosen, ok := sampler.weightedSample(50, rng, opt)
	if !ok || len(chosen) != 50 {
		t.Fatal("weighted sample")
	}
}

// TestBotCommandAllPassFallback checks that the rule bot, used when the search has no
// time to finish a single sampled deal, follows the same trick-avoiding habits as the
// all-pass tie-break instead of blindly playing the lowest card.
func TestBotCommandAllPassFallback(t *testing.T) {
	c := func(suit, rank int) Card { return Card(suit*8 + rank) }
	play := func(v View) Card {
		v.AllPass = true
		v.Actions = []string{"play"}
		command := BotCommand(v)
		if command.Action != "play" || len(command.Cards) != 1 {
			t.Fatalf("unexpected command %+v", command)
		}
		return command.Cards[0]
	}
	// Void in the led suit: dump the highest card, not the lowest.
	void := View{Trick: []Play{{Seat: 0, Card: c(0, 3)}, {Seat: 1, Card: c(0, 5)}},
		Hand: []Card{c(1, 0), c(2, 7)}, Legal: []Card{c(1, 0), c(2, 7)}}
	if got := play(void); got != c(2, 7) {
		t.Fatalf("all-pass void dump chose %v, want the ace", got)
	}
	// Following under: get rid of the highest card that still does not take the trick.
	follow := View{Trick: []Play{{Seat: 0, Card: c(0, 5)}},
		Hand: []Card{c(0, 2), c(0, 4)}, Legal: []Card{c(0, 2), c(0, 4)}}
	if got := play(follow); got != c(0, 4) {
		t.Fatalf("all-pass follow chose %v, want the higher safe card", got)
	}
	// Leading: the lowest card.
	lead := View{Hand: []Card{c(0, 0), c(1, 7)}, Legal: []Card{c(0, 0), c(1, 7)}}
	if got := play(lead); got != c(0, 0) {
		t.Fatalf("all-pass lead chose %v, want the lowest card", got)
	}
}

// TestSearchPrefersTieBreak checks how equally valued moves are chosen between: low to win
// tricks, high dumps and low leads to lose them.
func TestSearchPrefersTieBreak(t *testing.T) {
	c := func(suit, rank int) Card { return Card(suit*8 + rank) }
	prefers := func(v View, a, b Card) bool { return searchPrefers(v, a, b, false, nil) }
	allPass := View{AllPass: true, Trick: []Play{{Seat: 0, Card: c(0, 3)}, {Seat: 1, Card: c(0, 5)}}}
	// void in the lead suit: the ace of another suit is dumped, not the seven
	if !prefers(allPass, c(1, 7), c(2, 0)) || prefers(allPass, c(2, 0), c(1, 7)) {
		t.Fatal("all-pass, void: the higher card should be dumped")
	}
	// following: the highest card that does not take the trick (the nine lies under the jack)
	if !prefers(allPass, c(0, 4), c(0, 0)) || prefers(allPass, c(0, 0), c(0, 4)) {
		t.Fatal("all-pass, following under: the higher safe card should go")
	}
	// a card that takes the trick loses to one that does not
	if !prefers(allPass, c(0, 0), c(0, 6)) || prefers(allPass, c(0, 6), c(0, 0)) {
		t.Fatal("all-pass: a card that does not take the trick should be preferred")
	}
	// all take the trick: the lowest
	if !prefers(allPass, c(0, 6), c(0, 7)) {
		t.Fatal("all-pass, every card takes the trick: the lowest should go")
	}
	// leading to lose tricks: the lowest
	lead := View{AllPass: true}
	if !prefers(lead, c(0, 0), c(1, 7)) || prefers(lead, c(1, 7), c(0, 0)) {
		t.Fatal("all-pass, leading: the lowest card should lead")
	}
	// a contract keeps the old habit
	contract := View{Contract: &Contract{Level: 6, Suit: 0}, Declarer: 0, Turn: 0, Trick: []Play{{Seat: 1, Card: c(1, 3)}}}
	if !prefers(contract, c(1, 0), c(1, 6)) || prefers(contract, c(1, 6), c(1, 0)) {
		t.Fatal("contract, following: play low")
	}
	if !prefers(View{Contract: &Contract{Level: 6, Suit: 0}}, c(0, 7), c(0, 6)) {
		t.Fatal("contract, leading: the top of a sequence")
	}
	// a misere declarer loses tricks like an all-pass player
	misere := View{Contract: &Contract{Misere: true, Suit: 4}, Declarer: 0, Turn: 0, Trick: []Play{{Seat: 1, Card: c(0, 3)}}}
	if !prefers(misere, c(1, 7), c(2, 0)) {
		t.Fatal("misere declarer, void: the higher card should be dumped")
	}
	// ... but a misere defender wants tricks
	misere.Turn = 1
	if !prefers(misere, c(2, 0), c(1, 7)) {
		t.Fatal("misere defender: play low")
	}
	// the old habit, kept for comparisons: low when following, even in all-pass deals
	if !searchPrefers(allPass, c(1, 0), c(1, 7), true, nil) || searchPrefers(allPass, c(1, 7), c(1, 0), true, nil) {
		t.Fatal("legacy tie-break: play low")
	}
}

// TestSearchPrefersTouchingCardsChooseRandomly checks that a run of touching cards in one
// suit is treated as interchangeable (random choice), but only within the same take/safe
// group: a card that takes the trick must still lose to one that does not.
func TestSearchPrefersTouchingCardsChooseRandomly(t *testing.T) {
	c := func(suit, rank int) Card { return Card(suit*8 + rank) }
	lead := View{AllPass: true, Hand: []Card{c(0, 1), c(0, 2), c(0, 3)}}
	seen := map[Card]int{}
	for seed := int64(0); seed < 100; seed++ {
		rng := rand.New(rand.NewSource(seed))
		order := choicePriorities(lead.Hand, rng)
		best := lead.Hand[0]
		for _, card := range lead.Hand[1:] {
			if searchPrefers(lead, card, best, false, &order) {
				best = card
			}
		}
		seen[best]++
	}
	for _, card := range lead.Hand {
		if seen[card] == 0 {
			t.Fatalf("touching run never chose %v: %v", card, seen)
		}
	}
	// Following on a lead of the eight: the seven and eight are both safe and random, but
	// the nine takes the trick and must never be preferred to either of them.
	follow := View{AllPass: true, Hand: []Card{c(0, 0), c(0, 1), c(0, 2)},
		Trick: []Play{{Seat: 0, Card: c(0, 1)}}}
	order := choicePriorities(follow.Hand, rand.New(rand.NewSource(1)))
	if searchPrefers(follow, c(0, 2), c(0, 1), false, &order) || searchPrefers(follow, c(0, 2), c(0, 0), false, &order) {
		t.Fatal("a touching card that takes the trick must not be preferred to a safe one")
	}
	if !searchPrefers(follow, c(0, 1), c(0, 0), false, &order) && !searchPrefers(follow, c(0, 0), c(0, 1), false, &order) {
		t.Fatal("safe touching cards should be ordered one way or the other")
	}
}
