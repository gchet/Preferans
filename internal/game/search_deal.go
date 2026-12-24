package game

import (
	"math"
	"math/bits"
	"math/rand"
	"sort"
)

type searchSampler struct {
	completions map[uint32]float64
	base        searchPosition
	capacity    [6]int
	allowed     [32]uint8
	unknown     []Card
	talonSlots  []int
	// playedBy holds the cards each seat has played so far, to rebuild the declarer's whole
	// hand for the plausibility weights; discardKnown tells that the discard is not hidden.
	playedBy     [4]uint32
	discardKnown bool
	// me is the deciding seat; defence and auction are what the seats declared, for the
	// plausibility weights of the hidden defenders.
	me      int
	defence []int
	auction []AuctionCall
}

func cardMask(cards []Card) uint32 {
	var mask uint32
	for _, card := range cards {
		if card >= 0 && card < 32 {
			mask |= uint32(1) << card
		}
	}
	return mask
}

func newSearchSampler(situation BotSituation) (*searchSampler, bool) {
	v := situation.View
	n := len(v.Players)
	if n != 3 && n != 4 {
		return nil, false
	}
	d := &searchSampler{me: v.Seat, defence: v.Defence, auction: situation.Auction}
	d.base = searchPosition{dealer: -1, declarer: v.Declarer, turn: v.Turn, trickNo: v.TrickNo, allPass: v.AllPass}
	if v.Contract != nil {
		d.base.contract = *v.Contract
	}
	at := 0
	for offset := 1; offset <= n; offset++ {
		seat := (v.Dealer + offset) % n
		if n == 4 && seat == v.Dealer {
			continue
		}
		d.base.active[at] = seat
		at++
	}
	if n == 4 {
		d.base.dealer = v.Dealer
	}
	if v.TrickNo < 0 || v.TrickNo >= 10 || v.Turn < 0 || v.Turn >= n || len(v.Trick) > 3 {
		return nil, false
	}
	copy(d.base.taken[:], v.Taken)
	copy(d.base.trick[:], v.Trick)
	d.base.trickLen = len(v.Trick)
	used := uint32(0)
	for _, trick := range situation.PlayedTricks {
		for _, play := range trick {
			used |= cardMask([]Card{play.Card})
		}
	}
	for _, trick := range situation.PlayedTricks {
		for _, play := range trick {
			if play.Seat >= 0 && play.Seat < 4 {
				d.playedBy[play.Seat] |= cardMask([]Card{play.Card})
			}
		}
	}
	for _, play := range v.Trick {
		used |= cardMask([]Card{play.Card})
		if play.Seat >= 0 && play.Seat < 4 {
			d.playedBy[play.Seat] |= cardMask([]Card{play.Card})
		}
	}
	// The deciding hand and any genuinely visible/control hand are fixed.
	for seat, player := range v.Players {
		cards := player.Cards
		if seat == v.Seat {
			cards = v.Hand
		}
		if seat == v.Turn && len(v.PlayHand) > 0 {
			cards = v.PlayHand
		}
		mask := cardMask(cards)
		if len(cards) > 0 {
			if bits.OnesCount32(mask) != player.Count || used&mask != 0 {
				return nil, false
			}
			d.base.hands[seat] = mask
			used |= mask
		} else {
			d.capacity[seat] = player.Count
		}
	}
	if v.AllPass {
		for i := 0; i < 2; i++ {
			if i < len(v.Talon) {
				d.base.talon[i] = v.Talon[i]
				used |= cardMask([]Card{v.Talon[i]})
			} else {
				d.capacity[4]++
				d.talonSlots = append(d.talonSlots, i)
			}
		}
	} else {
		discarded := cardMask(situation.KnownDiscard)
		if v.TalonShown {
			discarded |= cardMask(v.Talon)
		}
		if discarded&used != 0 || bits.OnesCount32(discarded) > 2 {
			return nil, false
		}
		used |= discarded
		d.capacity[5] = 2 - bits.OnesCount32(discarded)
		d.discardKnown = d.capacity[5] == 0
	}
	tracker := cardMask(v.MisereCards)
	talon := cardMask(v.Talon)
	var forbidden [4]uint32
	for seat, suits := range situation.VoidSuits {
		if seat < 0 || seat >= n {
			continue
		}
		for _, suit := range suits {
			if suit >= 0 && suit < 4 {
				forbidden[seat] |= uint32(255) << (8 * suit)
			}
		}
	}
	for card := Card(0); card < 32; card++ {
		mask := uint32(1) << card
		if used&mask != 0 {
			continue
		}
		allow := uint8(0)
		for seat := 0; seat < 6; seat++ {
			if d.capacity[seat] == 0 {
				continue
			}
			if seat < 4 {
				if forbidden[seat]&mask != 0 {
					continue
				}
				// Public original talon cards can only remain with declarer or in discard.
				if !v.AllPass && talon&mask != 0 && seat != v.Declarer {
					continue
				}
				if tracker != 0 && v.Contract != nil && v.Contract.Misere {
					if (seat == v.Declarer) != (tracker&mask != 0) {
						continue
					}
				}
			}
			allow |= uint8(1) << seat
		}
		if allow == 0 {
			return nil, false
		}
		d.allowed[card] = allow
		d.unknown = append(d.unknown, card)
	}
	count := 0
	for _, capacity := range d.capacity {
		count += capacity
	}
	return d, count == len(d.unknown)
}

// completionCount counts unordered hand assignments satisfying all constraints.
// Weighting each branch by its completions samples the conditional uniform deal
// exactly, rather than biasing towards the first hand that still has room.
func (d *searchSampler) completionCount(index int, capacity [6]int) float64 {
	if index == len(d.unknown) {
		return 1
	}
	var key uint32
	for slot, count := range capacity {
		key |= uint32(count) << (4 * slot)
	}
	if value, ok := d.completions[key]; ok {
		return value
	}
	total := 0.0
	card := d.unknown[index]
	for slot := 0; slot < 6; slot++ {
		if capacity[slot] == 0 || d.allowed[card]&(uint8(1)<<slot) == 0 {
			continue
		}
		next := capacity
		next[slot]--
		total += d.completionCount(index+1, next)
	}
	d.completions[key] = total
	return total
}

func (d *searchSampler) sample(rng *rand.Rand) (searchPosition, bool) {
	allocated, ok := d.sampleAlloc(rng)
	if !ok {
		return d.base, false
	}
	// Two unseen talon cards are led in either order with equal chance.
	return d.build(allocated, len(d.talonSlots) == 2 && rng.Intn(2) == 1), true
}

// sampleWeighted is sample with the plausibility weight of the drawn deal, so that the
// caller can weigh it without building a pool of candidates first.
func (d *searchSampler) sampleWeighted(rng *rand.Rand, opt SearchOptions) (searchPosition, float64, bool) {
	allocated, ok := d.sampleAlloc(rng)
	if !ok {
		return d.base, 0, false
	}
	weight := d.weight(allocated, opt)
	return d.build(allocated, len(d.talonSlots) == 2 && rng.Intn(2) == 1), weight, true
}

// sampleAlloc deals the unknown cards at random among the slots that can still take them.
func (d *searchSampler) sampleAlloc(rng *rand.Rand) ([6]uint32, bool) {
	if d.completions == nil {
		d.completions = map[uint32]float64{}
	}
	capacity := d.capacity
	var allocated [6]uint32
	for index, card := range d.unknown {
		total := d.completionCount(index, capacity)
		if total == 0 {
			return [6]uint32{}, false
		}
		choice := rng.Float64() * total
		selected := -1
		for slot := 0; slot < 6; slot++ {
			if capacity[slot] == 0 || d.allowed[card]&(uint8(1)<<slot) == 0 {
				continue
			}
			next := capacity
			next[slot]--
			weight := d.completionCount(index+1, next)
			if weight == 0 {
				continue
			}
			selected = slot
			if choice < weight {
				break
			}
			choice -= weight
		}
		if selected < 0 {
			return [6]uint32{}, false
		}
		capacity[selected]--
		allocated[selected] |= uint32(1) << card
	}
	return allocated, true
}

// build is the position with the unknown cards dealt as allocated says. The unseen talon
// cards of an all-pass deal go to the talon slots lowest first, or highest first if reversed.
func (d *searchSampler) build(allocated [6]uint32, reversed bool) searchPosition {
	p := d.base
	for seat := 0; seat < 4; seat++ {
		p.hands[seat] |= allocated[seat]
	}
	unseen := allocated[4]
	for i, index := range d.talonSlots {
		var card Card
		if reversed && i == 0 && len(d.talonSlots) == 2 {
			card = Card(31 - bits.LeadingZeros32(unseen))
		} else {
			card = Card(bits.TrailingZeros32(unseen))
		}
		unseen &^= uint32(1) << card
		p.talon[index] = card
	}
	return p
}

// weighs tells whether the plausibility weights apply: the declarer's hand or discard is
// hidden in a suit or no-trump contract played after the talon, and a weight is asked for.
func (d *searchSampler) weighs(opt SearchOptions) bool {
	c := d.base.contract
	if d.base.allPass || d.base.declarer < 0 || c.Misere || c.Suit < 0 || c.Suit > 4 {
		return false
	}
	if (opt.Belief > 0 || opt.DiscardBeta > 0) && (d.capacity[d.base.declarer] > 0 || (d.capacity[5] > 0 && !c.NoTalon)) {
		return true
	}
	if opt.DefenceSigma <= 0 && opt.DefenceBidSigma <= 0 {
		return false
	}
	for seat := 0; seat < 4; seat++ {
		if seat != d.base.declarer && seat != d.me && d.capacity[seat] > 0 {
			return true
		}
	}
	return false
}

// defenceWeight says how plausible the hidden defenders' hands of a deal are, given what they
// declared: a defender who whisted should hold some defensive strength and one who passed (or
// took the half) little (DefenceSigma, DefenceTricks); and the calls each made in the auction
// should fit his hand (DefenceBidSigma, see simAuctionWeight).
func (d *searchSampler) defenceWeight(allocated [6]uint32, opt SearchOptions) float64 {
	declarer := d.base.declarer
	w := 1.0
	var hidden [4]uint32
	for seat := 0; seat < 4; seat++ {
		if seat == declarer || seat == d.me || d.capacity[seat] == 0 {
			continue
		}
		hidden[seat] = d.base.hands[seat] | allocated[seat] | d.playedBy[seat]
		if opt.DefenceSigma <= 0 || seat >= len(d.defence) || d.defence[seat] == 0 {
			continue
		}
		threshold := opt.DefenceTricks
		if threshold <= 0 {
			threshold = 3
		}
		strength := handTricks(simCards(hidden[seat]), d.base.contract.Suit)
		whists := 1 / (1 + math.Exp(-(strength-threshold)/opt.DefenceSigma))
		if d.defence[seat] != 2 {
			whists = 1 - whists
		}
		w *= math.Max(whists, 1e-3)
	}
	if opt.DefenceBidSigma > 0 && len(d.auction) > 0 {
		sim := DefaultSimOptions()
		sim.BidSigma = opt.DefenceBidSigma
		w *= simAuctionWeight(&sim, hidden, d.auction, d.me)
	}
	return w
}

// weight says how plausible a deal is, given that the declarer bid and played the contract:
//
//   - the declarer's whole hand (what is left and what was played) should be worth about
//     the contract: a hand far weaker or stronger than the bid is unlikely (Belief is the
//     width of that fit in tricks);
//   - the two discarded cards were chosen by the declarer, who keeps the stronger hand:
//     among the pairs that could have been discarded from the twelve cards, the more a pair
//     leaves the hand worth, the likelier it is (DiscardBeta is how sharply; the weight is
//     the probability of the actual pair among all pairs, times their number).
//
// The deals are drawn uniformly, so a deal that is weighed 1 stands for a typical one.
func (d *searchSampler) weight(allocated [6]uint32, opt SearchOptions) float64 {
	declarer := d.base.declarer
	c := d.base.contract
	final := d.base.hands[declarer] | allocated[declarer] | d.playedBy[declarer]
	cards := simCards(final)
	tricks := handTricks(cards, c.Suit)
	w := 1.0
	if opt.Belief > 0 {
		gap := tricks - float64(c.Level)
		w = math.Exp(-gap * gap / (2 * opt.Belief * opt.Belief))
	}
	if opt.DiscardBeta > 0 && !d.discardKnown && !c.NoTalon && bits.OnesCount32(allocated[5]) == 2 {
		all := simCards(final | allocated[5])
		hand := make([]Card, 0, len(all))
		sum, pairs := 0.0, 0
		for i := 0; i < len(all); i++ {
			for j := i + 1; j < len(all); j++ {
				hand = hand[:0]
				for k, card := range all {
					if k != i && k != j {
						hand = append(hand, card)
					}
				}
				sum += math.Exp(opt.DiscardBeta * (handTricks(hand, c.Suit) - tricks))
				pairs++
			}
		}
		// exp(beta*(tricks(kept) - tricks(kept))) = 1 for the actual pair, so its probability
		// among the pairs is 1/sum, and the weight against a uniform pair is pairs/sum.
		w *= float64(pairs) / sum
	}
	if opt.DefenceSigma > 0 || opt.DefenceBidSigma > 0 {
		w *= d.defenceWeight(allocated, opt)
	}
	return w
}

// enumerate lists every deal of the unknown cards consistent with what is known, each
// exactly once (both orders of two unseen talon cards), when there are at most limit of
// them; otherwise it reports false and the caller samples. The deals are equally likely
// unless plausibility weights are asked for, and then their weighted average is the exact
// expectation that sampling only estimates. Deals come most plausible first when weighted;
// otherwise shuffled, so that a search cut short by the clock still sees an unbiased part.
func (d *searchSampler) enumerate(limit int, rng *rand.Rand, opt SearchOptions) ([]searchPosition, []float64, bool) {
	if d.completions == nil {
		d.completions = map[uint32]float64{}
	}
	total := d.completionCount(0, d.capacity)
	orders := 1
	if len(d.talonSlots) == 2 {
		orders = 2
	}
	if total == 0 || total*float64(orders) > float64(limit) {
		return nil, nil, false
	}
	weighted := d.weighs(opt)
	var out []searchPosition
	var weights []float64
	var walk func(index int, capacity [6]int, allocated [6]uint32)
	walk = func(index int, capacity [6]int, allocated [6]uint32) {
		if index == len(d.unknown) {
			w := 1.0
			if weighted {
				w = d.weight(allocated, opt)
			}
			for o := 0; o < orders; o++ {
				out = append(out, d.build(allocated, o == 1))
				weights = append(weights, w)
			}
			return
		}
		card := d.unknown[index]
		for slot := 0; slot < 6; slot++ {
			if capacity[slot] == 0 || d.allowed[card]&(uint8(1)<<slot) == 0 {
				continue
			}
			next := capacity
			next[slot]--
			if d.completionCount(index+1, next) == 0 {
				continue
			}
			taken := allocated
			taken[slot] |= uint32(1) << card
			walk(index+1, next, taken)
		}
	}
	walk(0, d.capacity, [6]uint32{})
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	if weighted {
		sort.SliceStable(order, func(a, b int) bool { return weights[order[a]] > weights[order[b]] })
	} else {
		rng.Shuffle(len(order), func(i, j int) { order[i], order[j] = order[j], order[i] })
	}
	positions := make([]searchPosition, len(out))
	sorted := make([]float64, len(out))
	for i, k := range order {
		positions[i], sorted[i] = out[k], weights[k]
	}
	if !weighted {
		sorted = nil
	}
	return positions, sorted, true
}

// weightedSample draws n deals with probability proportional to their plausibility: it
// deals a pool of candidates at random and resamples the pool by weight, so that the search
// can average the chosen deals with equal weights. It reports false when nothing is
// plausible or no deal can be dealt, and the caller samples uniformly instead.
func (d *searchSampler) weightedSample(n int, rng *rand.Rand, opt SearchOptions) ([]searchPosition, bool) {
	pool := min(max(n*8, 64), 20000)
	positions := make([]searchPosition, 0, pool)
	cumulative := make([]float64, 0, pool)
	sum := 0.0
	for i := 0; i < pool; i++ {
		allocated, ok := d.sampleAlloc(rng)
		if !ok {
			return nil, false
		}
		sum += d.weight(allocated, opt)
		positions = append(positions, d.build(allocated, len(d.talonSlots) == 2 && rng.Intn(2) == 1))
		cumulative = append(cumulative, sum)
	}
	if sum < 1e-9 {
		return nil, false
	}
	chosen := make([]searchPosition, 0, n)
	for i := 0; i < n; i++ {
		x := rng.Float64() * sum
		at := sort.SearchFloat64s(cumulative, x)
		chosen = append(chosen, positions[min(at, len(positions)-1)])
	}
	return chosen, true
}
