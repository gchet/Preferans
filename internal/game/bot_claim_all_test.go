package game

import (
	"context"
	"testing"
)

func TestBotClaimsAll(t *testing.T) {
	top := View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{7, 15, 23}, TrickNo: 7}
	cases := []struct {
		name    string
		view    View
		unknown []Card
		want    bool
	}{
		{"every suit headed", top, []Card{0, 8, 16, 1, 9, 17}, true},
		{"only the suits in hand", top, []Card{0, 8, 16}, true},
		{"higher card outside", View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{3, 15, 23}, TrickNo: 7}, []Card{4, 8}, false},
		{"suit the declarer lacks", View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{7, 15, 31}, TrickNo: 7}, []Card{16}, false},
		{"no card left outside", View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{7, 15, 23}, TrickNo: 7}, nil, true},
		{"trump outside", View{Contract: &Contract{Level: 7, Suit: 0}, Hand: []Card{7, 15, 23}, TrickNo: 7}, []Card{0, 8}, false},
		{"all trumps inside", View{Contract: &Contract{Level: 7, Suit: 0}, Hand: []Card{7, 15, 23}, TrickNo: 7}, []Card{8, 16}, true},
		{"misere", View{Contract: &Contract{Level: 7, Misere: true}, Hand: []Card{7, 15, 23}, TrickNo: 7}, []Card{0}, false},
		{"raspasy", View{AllPass: true, Hand: []Card{7, 15, 23}, TrickNo: 7}, []Card{0}, false},
		{"mid trick", View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{7, 15, 23}, TrickNo: 7, Trick: []Play{{Seat: 1, Card: 0}}}, []Card{8}, false},
		{"hand size mismatch", View{Contract: &Contract{Level: 7, Suit: 4}, Hand: []Card{7, 15}, TrickNo: 7}, []Card{0}, false},
	}
	for _, c := range cases {
		if got := botClaimsAll(c.view, c.unknown); got != c.want {
			t.Errorf("%s: botClaimsAll = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestClaimRejectionIsRemembered(t *testing.T) {
	s := claimState(t, 3, Contract{Level: 7, Suit: 1})
	s = stepClaim(t, s, s.Declarer, "claim", 3)
	if s.ClaimRejected {
		t.Fatal("rejection flag set before the answer")
	}
	reviewers := s.claimReviewers()
	s = step(t, s, reviewers[0], "reject-claim", nil)
	if !s.ClaimRejected {
		t.Fatal("rejected claim not remembered")
	}
	if v := s.View(s.Declarer); !v.ClaimRejected {
		t.Fatal("view does not carry the rejected claim")
	}
}

// The local bot proposes the claim instead of searching when its own cards make the rest
// of the deal unavoidable.
func TestSearchClaimsUnavoidableEnding(t *testing.T) {
	played := []Card{2, 3, 4, 5, 6, 10, 11, 12, 13, 14, 18, 19, 20, 21, 22, 25, 26, 27, 28, 29, 30}
	tricks := make([][]Play, 0, 7)
	for i := 0; i < len(played); i += 3 {
		tricks = append(tricks, []Play{{Seat: 0, Card: played[i]}, {Seat: 1, Card: played[i+1]}, {Seat: 2, Card: played[i+2]}})
	}
	contract := Contract{Level: 7, Suit: 4}
	view := View{
		ID: "ending", Revision: 1, Seat: 0, Dealer: 2, Declarer: 0, Stage: "play", Turn: 0,
		Contract: &contract, TrickNo: 7, Taken: []int{5, 1, 1},
		Hand:    []Card{7, 15, 23},
		Players: []SeatView{{Count: 3}, {Count: 3}, {Count: 3}},
		Actions: []string{"play", "claim"}, Legal: []Card{7},
		Rules: DefaultRules(),
	}
	situation := BotSituation{View: view, PlayedTricks: tricks, KnownDiscard: []Card{24, 31}}
	command, _ := SearchBotCommand(context.Background(), situation, SearchOptions{Seed: 1, ClaimAll: true})
	if command.Action != "claim" || command.Tricks != 3 {
		t.Fatalf("got %q %d, want claim 3", command.Action, command.Tricks)
	}
	view.ClaimRejected = true
	situation.View = view
	command, _ = SearchBotCommand(context.Background(), situation, SearchOptions{Seed: 1, ClaimAll: true, Samples: 4, Enumerate: 4})
	if command.Action == "claim" {
		t.Fatal("claim repeated after a rejection")
	}
}

// A defender settles a claim of all remaining tricks at once when the revealed declarer
// hand takes every trick that is left.
func TestSearchAcceptsUnavoidableClaim(t *testing.T) {
	deck := func(used ...Card) []Card {
		taken := map[Card]bool{}
		for _, c := range used {
			taken[c] = true
		}
		var rest []Card
		for c := Card(0); c < 32; c++ {
			if !taken[c] {
				rest = append(rest, c)
			}
		}
		return rest
	}
	settle := func(declarer []Card, discard []Card) (Command, error) {
		mine := []Card{0, 8, 16}
		partner := []Card{1, 9, 17}
		played := deck(append(append(append([]Card{}, declarer...), mine...), append(partner, discard...)...)...)
		tricks := make([][]Play, 0, 7)
		for i := 0; i < len(played); i += 3 {
			tricks = append(tricks, []Play{{Seat: 0, Card: played[i]}, {Seat: 1, Card: played[i+1]}, {Seat: 2, Card: played[i+2]}})
		}
		claim := 3
		contract := Contract{Level: 7, Suit: 4}
		view := View{
			ID: "claim", Revision: 2, Seat: 1, Dealer: 2, Declarer: 0, Stage: "play", Turn: 2,
			Contract: &contract, Claim: &claim, TrickNo: 7, Taken: []int{5, 1, 1},
			Hand: mine,
			Players: []SeatView{
				{Count: 3, Cards: declarer},
				{Count: 3, Cards: mine},
				{Count: 3},
			},
			Actions: []string{"accept-claim", "reject-claim"},
			Rules:   DefaultRules(),
		}
		command, _ := SearchBotCommand(context.Background(), BotSituation{View: view, PlayedTricks: tricks}, SearchOptions{Seed: 1})
		return command, nil
	}
	command, _ := settle([]Card{7, 15, 23}, []Card{2, 10})
	if command.Action != "accept-claim" {
		t.Fatalf("unavoidable claim answered %q", command.Action)
	}
	command, _ = settle([]Card{6, 15, 23}, []Card{7, 10})
	if command.Action != "reject-claim" {
		t.Fatalf("doubtful claim answered %q", command.Action)
	}
}

// claimReviewerSituation builds the end of a three-player deal where the declarer holds the
// king of clubs and one trump, the reviewer holds the ace of each, and the hidden partner has
// only lower clubs. Eight tricks are already played.
func claimReviewerSituation() BotSituation {
	declarer := []Card{6, 14}  // K spades (trump), K clubs
	mine := []Card{7, 15}      // A spades, A clubs
	partner := []Card{8, 9}    // 7 clubs, 8 clubs
	// Leave the 9 and 10 of clubs as the two undealt cards so every unknown non-own card is
	// a club below the king.
	skip := map[Card]bool{6: true, 7: true, 10: true, 11: true, 14: true, 15: true}
	for _, c := range partner {
		skip[c] = true
	}
	var played []Card
	for c := Card(0); c < 32; c++ {
		if !skip[c] {
			played = append(played, c)
		}
	}
	var tricks [][]Play
	for i := 0; i+2 < len(played); i += 3 {
		tricks = append(tricks, []Play{{Seat: 0, Card: played[i]}, {Seat: 1, Card: played[i+1]}, {Seat: 2, Card: played[i+2]}})
	}
	claim := 2
	contract := Contract{Level: 8, Suit: 0}
	return BotSituation{
		View: View{
			ID: "claim", Revision: 2, Seat: 1, Dealer: 2, Declarer: 0, Stage: "play", Turn: 2,
			Contract: &contract, Claim: &claim, TrickNo: 8, Taken: []int{6, 1, 1},
			Hand: mine,
			Players: []SeatView{
				{Count: 2, Cards: declarer},
				{Count: 2, Cards: mine},
				{Count: 2},
			},
			Actions: []string{"accept-claim", "reject-claim"},
			Rules:   DefaultRules(),
		},
		PlayedTricks: tricks,
	}
}

// A reviewer's own cards can beat the declarer even though the sampler does not list them
// among the unknown cards; the claim must not be accepted against a higher card.
func TestClaimReviewerIncludesOwnHand(t *testing.T) {
	if ok, judged := claimUnavoidable(claimReviewerSituation()); !judged || ok {
		t.Fatalf("reviewer holds the ace of trumps: accepted=%v judged=%v", ok, judged)
	}
	// Without the reviewer's hand in the check, the same ending looks unavoidable.
	situation := claimReviewerSituation()
	unknown := []Card{8, 9, 10, 11}
	if !handTakesRest([]Card{6, 14}, Contract{Level: 8, Suit: 0}, 8, nil, unknown) {
		t.Fatal("control ending should be unavoidable when the reviewer's aces are not counted")
	}
	_ = situation
}

// With open defence the declarer sees both defenders' hands, so the sampler has no unknown
// cards left. The claim must still read those visible hands: a visible king of clubs beats
// the declarer's queen and must stop the claim.
func TestBotClaimsAllCountsVisibleHands(t *testing.T) {
	contract := Contract{Level: 7, Suit: 0}
	situation := func(opponentClubs []Card) View {
		return View{
			Seat: 0, Declarer: 0, TrickNo: 5, Contract: &contract,
			Hand: []Card{7, 6, 5, 13, 21}, // Q spades, Q clubs, Q diamonds, two lower spades
			Players: []SeatView{
				{Count: 5, Cards: []Card{7, 6, 5, 13, 21}},
				{Count: 5, Cards: opponentClubs},
				{Count: 5, Cards: []Card{16, 17, 18, 19, 20}},
			},
		}
	}
	if botClaimsAll(situation([]Card{14, 9, 10, 11, 12}), nil) {
		t.Fatal("a visible king of clubs beats the declarer's queen, so the claim is wrong")
	}
	if !botClaimsAll(situation([]Card{8, 9, 10, 11, 12}), nil) {
		t.Fatal("every visible card is lower than the declarer's: the claim is sound")
	}
}
