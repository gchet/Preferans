package game

import (
	"context"
	"math/bits"
	"time"
)

// botClaimsAll reports whether the rest of the deal is a formality for the declarer: every
// card the other seats may still hold is lower than the declarer's card of the same suit, and
// no trump is left outside its hand, so no lead and no ruff can take a trick from it. Only
// visible information is used (unknown discards count as held), so the claim cannot be wrong;
// the search is not needed to see such an ending.
func botClaimsAll(v View, unknown []Card) bool {
	if v.Contract == nil || v.Contract.Misere || v.AllPass {
		return false
	}
	return handTakesRest(v.Hand, *v.Contract, v.TrickNo, v.Trick, cardsOutside(v, unknown))
}

// cardsOutside lists every card the declarer does not hold: the hands other seats show it
// (open defence and a revealed declarer make them visible) and the cards the sampler still
// has to deal to them. Checking only the unknown cards would pass an ending where a visible
// defender holds the very card that beats the declarer.
func cardsOutside(v View, unknown []Card) []Card {
	out := make([]Card, 0, len(unknown)+10*len(v.Players))
	for seat, player := range v.Players {
		if seat == v.Declarer || seat == v.Seat {
			continue
		}
		out = append(out, player.Cards...)
	}
	if v.Declarer != v.Seat {
		out = append(out, v.Hand...)
	}
	return append(out, unknown...)
}

// handTakesRest is botClaimsAll for a concrete hand: at the start of a trick before trickNo,
// every suit the other seats may still hold is headed by hand and no trump lies outside it.
// A defender can apply it to the declarer's hand, which a claim reveals.
func handTakesRest(hand []Card, contract Contract, trickNo int, trick []Play, unknown []Card) bool {
	if contract.Misere || len(trick) != 0 || trickNo < 0 || trickNo >= 10 || len(hand) != 10-trickNo {
		return false
	}
	trump := contract.Suit
	var outside [4]int
	for suit := range outside {
		outside[suit] = -1
	}
	for _, card := range unknown {
		suit := card.Suit()
		if suit < 0 || suit > 3 {
			return false
		}
		if trump < 4 && suit == trump {
			return false
		}
		if card.Rank() > outside[suit] {
			outside[suit] = card.Rank()
		}
	}
	for suit := 0; suit < 4; suit++ {
		if outside[suit] < 0 {
			continue
		}
		mine := -1
		for _, card := range hand {
			if card.Suit() == suit && card.Rank() > mine {
				mine = card.Rank()
			}
		}
		if mine <= outside[suit] {
			return false
		}
	}
	return true
}

// ClaimBotCommand proves a proposed distribution using only visible hands.
// A timeout or incomplete information keeps the conservative refusal.
func ClaimBotCommand(ctx context.Context, v View) (Command, SearchStats) {
	c := Command{ID: ID(), Seat: v.Seat, Round: v.Round, Revision: v.Revision, Action: "reject-claim"}
	stats := SearchStats{}
	if v.Claim == nil || v.Contract == nil || v.AllPass {
		return c, stats
	}
	remaining := 10 - v.TrickNo
	if *v.Claim < 0 || *v.Claim > remaining {
		return c, stats
	}
	if (!v.Contract.Misere && *v.Claim == 0) || (v.Contract.Misere && *v.Claim == remaining) {
		c.Action = "accept-claim"
		return c, stats
	}
	p, ok := claimPosition(v)
	if !ok {
		return c, stats
	}
	solver := claimSolver{ctx: ctx, target: p.taken[p.declarer] + *v.Claim, misere: v.Contract.Misere, memo: map[claimKey]bool{}}
	accepted, complete := solver.prove(p)
	stats.Nodes = solver.nodes
	if complete && accepted {
		c.Action = "accept-claim"
	}
	return c, stats
}

// claimPosition builds the position from the hands the viewer can see. It fails unless every
// card left in the deal is visible to him.
func claimPosition(v View) (searchPosition, bool) {
	var none searchPosition
	n := len(v.Players)
	if (n != 3 && n != 4) || v.Declarer < 0 || v.Declarer >= n || v.Turn < 0 || v.Turn >= n || len(v.Trick) > 2 {
		return none, false
	}
	p := searchPosition{declarer: v.Declarer, turn: v.Turn, trickNo: v.TrickNo, contract: *v.Contract}
	copy(p.taken[:], v.Taken)
	copy(p.trick[:], v.Trick)
	p.trickLen = len(v.Trick)
	occupied := uint32(0)
	count := 0
	for offset := 1; offset <= n; offset++ {
		seat := (v.Dealer + offset) % n
		if n == 4 && seat == v.Dealer {
			continue
		}
		p.active[count] = seat
		count++
		cards := v.Players[seat].Cards
		if seat == v.Seat {
			cards = v.Hand
		}
		mask := cardMask(cards)
		if len(cards) != v.Players[seat].Count || bits.OnesCount32(mask) != len(cards) || mask&occupied != 0 {
			return none, false
		}
		p.hands[seat] = mask
		occupied |= mask
	}
	for _, play := range v.Trick {
		mask := cardMask([]Card{play.Card})
		if mask == 0 || occupied&mask != 0 {
			return none, false
		}
		occupied |= mask
	}
	if p.remaining()+p.trickLen != (10-v.TrickNo)*3 {
		return none, false
	}
	return p, true
}

const (
	// claimBudget bounds the proof behind a proposal; without a proof the card is just played.
	claimBudget = 1500 * time.Millisecond
	// With this many tricks or fewer the declarer proposes the exact result even though a
	// mistake of the defence could still give him more: so late in an open hand it rarely does.
	claimLateTricks = 6
)

// botClaimValue finds the proposal of a declarer who sees every card (open defence): the
// number of the remaining tricks he gets with both sides playing perfectly. It is offered when
// no play of the defence can improve it for him, or when claimLateTricks or fewer are left.
func botClaimValue(ctx context.Context, v View) (int, bool) {
	if v.Contract == nil || v.AllPass || v.Seat != v.Declarer || v.Turn != v.Declarer {
		return 0, false
	}
	remaining := 10 - v.TrickNo
	if remaining < 2 {
		return 0, false
	}
	p, ok := claimPosition(v)
	if !ok {
		return 0, false
	}
	ctx, cancel := context.WithTimeout(ctx, claimBudget)
	defer cancel()
	misere, taken := v.Contract.Misere, p.taken[p.declarer]
	value := -1
	for i := 0; i <= remaining; i++ {
		// normal play: the largest count he can force; misere: the smallest he can hold to
		tricks := remaining - i
		if misere {
			tricks = i
		}
		solver := claimSolver{ctx: ctx, target: taken + tricks, misere: misere, memo: map[claimKey]bool{}}
		holds, complete := solver.prove(p)
		if !complete {
			return 0, false
		}
		if holds {
			value = tricks
			break
		}
	}
	if value < 0 {
		return 0, false
	}
	if remaining <= claimLateTricks || (misere && value == 0) || (!misere && value == remaining) {
		return value, true
	}
	// Is there any line, with the defence helping, that would do better for him?
	better := taken + value + 1
	if misere {
		better = taken + value - 1
	}
	solver := claimSolver{ctx: ctx, target: better, misere: misere, anyLine: true, memo: map[claimKey]bool{}}
	reachable, complete := solver.prove(p)
	return value, complete && !reachable
}
type claimKey struct {
	hands                 [4]uint32
	trick                 [3]Play
	turn, trickLen, taken int
}
type claimSolver struct {
	ctx    context.Context
	target int
	misere bool
	nodes  int
	// anyLine asks whether some line reaches the target, every seat helping.
	anyLine bool
	memo   map[claimKey]bool
}

// Declarer maximizes normal tricks and minimizes misere tricks; defenders
// cooperate in the opposite direction. Beneficial concessions are accepted.
func (s *claimSolver) prove(p searchPosition) (bool, bool) {
	s.nodes++
	if s.ctx.Err() != nil {
		return false, false
	}
	taken := p.taken[p.declarer]
	if s.misere {
		if taken > s.target {
			return false, true
		}
		if taken+10-p.trickNo <= s.target {
			return true, true
		}
	} else {
		if taken >= s.target {
			return true, true
		}
		if taken+10-p.trickNo < s.target {
			return false, true
		}
	}
	if p.trickNo == 10 {
		return s.misere, true
	}
	key := claimKey{hands: p.hands, turn: p.turn, trickLen: p.trickLen, taken: taken}
	copy(key.trick[:], p.trick[:p.trickLen])
	if answer, ok := s.memo[key]; ok {
		return answer, true
	}
	moves := p.legal()
	if moves == 0 {
		return false, false
	}
	declarerTurn := s.anyLine || p.turn == p.declarer
	result := !declarerTurn
	others := uint32(0)
	for seat, hand := range p.hands {
		if seat != p.turn {
			others |= hand
		}
	}
	for _, play := range p.trick[:p.trickLen] {
		others |= uint32(1) << play.Card
	}
	previous := Card(-1)
	for moves != 0 {
		card := Card(bits.Len32(moves) - 1)
		moves &^= uint32(1) << card
		// Adjacent ranks with no intervening opponent/trick card are equivalent.
		if previous >= 0 && previous.Suit() == card.Suit() {
			between := ((uint32(1) << previous) - 1) &^ ((uint32(1) << (card + 1)) - 1)
			if others&between == 0 {
				continue
			}
		}
		previous = card
		next := p
		next.play(card)
		answer, complete := s.prove(next)
		if !complete {
			return false, false
		}
		if answer == declarerTurn {
			result = answer
			break
		}
	}
	// Keep the cache bounded on tablets; uncached branches remain exact.
	if len(s.memo) < 65536 {
		s.memo[key] = result
	}
	return result, true
}
