package game

import (
	"context"
	"math/bits"
	"math/rand"
	"testing"
)

// The proposal is the exact result of perfect play. Above claimLateTricks it is made only when
// no line, the defence helping, would give the declarer more (misere: fewer).
func TestBotClaimValueMatchesExhaustivePlay(t *testing.T) {
	type walkKey struct {
		hands                 [4]uint32
		trick                 [3]Play
		turn, trickLen, taken int
		helped                bool
	}
	rng := rand.New(rand.NewSource(20261230))
	proposed, withheld := 0, 0
	for i := 0; i < 300; i++ {
		remaining := 2 + i%5 // 2..6 tricks, within claimLateTricks
		if i%20 == 19 {
			remaining = claimLateTricks + 1 // here the proposal depends on the hope of the declarer
		}
		cards := rng.Perm(32)
		p := searchPosition{active: [3]int{0, 1, 2}, declarer: 0, turn: 0, trickNo: 10 - remaining, contract: Contract{Level: 8, Suit: i % 5, Misere: i%7 == 0}}
		v := View{Seat: 0, Declarer: 0, Turn: 0, Dealer: 2, TrickNo: p.trickNo, Taken: []int{10 - remaining, 0, 0}, Contract: &p.contract}
		p.taken[0] = 10 - remaining
		for seat := 0; seat < 3; seat++ {
			hand := []Card{}
			for k := 0; k < remaining; k++ {
				hand = append(hand, Card(cards[seat*remaining+k]))
			}
			p.hands[seat] = cardMask(hand)
			v.Players = append(v.Players, SeatView{Count: remaining, Cards: hand})
		}
		v.Hand = v.Players[0].Cards
		// best is the declarer's result with perfect play, hope the best any line gives him
		var walk func(searchPosition, bool) int
		seen := map[walkKey]int{}
		walk = func(q searchPosition, helped bool) int {
			if q.trickNo == 10 {
				return q.taken[0]
			}
			key := walkKey{hands: q.hands, turn: q.turn, trickLen: q.trickLen, taken: q.taken[0], helped: helped}
			copy(key.trick[:], q.trick[:q.trickLen])
			if value, ok := seen[key]; ok {
				return value
			}
			maximize := (helped || q.turn == 0) != q.contract.Misere
			best, first := 0, true
			for moves := q.legal(); moves != 0; {
				card := Card(bits.TrailingZeros32(moves))
				moves &^= uint32(1) << card
				next := q
				next.play(card)
				value := walk(next, helped)
				if first || maximize && value > best || !maximize && value < best {
					best, first = value, false
				}
			}
			seen[key] = best
			return best
		}
		exact, hope := walk(p, false)-p.taken[0], walk(p, true)-p.taken[0]
		got, ok := botClaimValue(context.Background(), v)
		if want := remaining <= claimLateTricks || exact == hope; ok != want {
			t.Fatalf("case %d: proposed=%v, want %v (%d tricks left, exact %d, hope %d)", i, ok, want, remaining, exact, hope)
		}
		if !ok {
			withheld++
			continue
		}
		proposed++
		if got != exact {
			t.Fatalf("case %d: proposed %d, exact result %d", i, got, exact)
		}
	}
	if proposed == 0 || withheld == 0 {
		t.Fatalf("the cases do not cover both answers: proposed %d, withheld %d", proposed, withheld)
	}
	t.Logf("proposed %d, withheld %d", proposed, withheld)
}

func TestBotClaimValueNeedsAllCards(t *testing.T) {
	v := View{Seat: 0, Declarer: 0, Turn: 0, Dealer: 2, TrickNo: 8, Taken: []int{8, 0, 0}, Contract: &Contract{Level: 8, Suit: 1},
		Hand: []Card{7, 15}, Players: []SeatView{{Count: 2}, {Count: 2}, {Count: 2}}}
	if _, ok := botClaimValue(context.Background(), v); ok {
		t.Fatal("a proposal was made without seeing the defenders' cards")
	}
}
