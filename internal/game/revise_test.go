package game

import (
	"slices"
	"testing"
)

// Until a defender answers, the declarer may take the declaration back or leave without three.
func TestDeclarerRevisesBeforeDefenceAnswers(t *testing.T) {
	for _, n := range []int{3, 4} {
		s := auctionWinner(t, n, DefaultRules(), Contract{Level: 6, Suit: 1})
		d := s.Declarer
		before := append([]Card{}, s.Hands[d]...)
		if s.View(d).CanRevise {
			t.Fatalf("%d players: revise offered before the declaration", n)
		}
		declared := step(t, s, d, "declare", &Contract{Level: 6, Suit: 2}, before[0], before[1])
		if declared.Stage != "defend" || len(declared.Hands[d]) != 10 {
			t.Fatalf("%d players: unexpected state after declare", n)
		}
		v := declared.View(d)
		if !v.CanRevise || !v.ReviseThree || len(v.Discard) != 2 {
			t.Fatalf("%d players: declarer cannot revise: %+v", n, v)
		}
		for seat := range declared.Players {
			if seat != d && (declared.View(seat).CanRevise || len(declared.View(seat).Discard) != 0) {
				t.Fatalf("%d players: seat %d sees the revise option", n, seat)
			}
		}
		if _, err := Apply(declared, Command{ID: ID(), Seat: declared.Defenders[0], Revision: declared.Revision, Action: "revise"}, nil); err == nil {
			t.Fatalf("%d players: a defender revised the declaration", n)
		}
		revised := step(t, declared, d, "revise", nil)
		if revised.Stage != "discard" || revised.Turn != d || revised.Actor() != d || revised.Contract != nil || len(revised.Discard) != 0 {
			t.Fatalf("%d players: move did not return to the declarer", n)
		}
		after := append([]Card{}, revised.Hands[d]...)
		slices.Sort(after)
		slices.Sort(before)
		if !slices.Equal(after, before) {
			t.Fatalf("%d players: hand not restored", n)
		}
		if revised.View(d).CanRevise || slices.Contains(revised.View(d).Actions, "revise") {
			t.Fatalf("%d players: revise offered while the declarer chooses", n)
		}
		again := step(t, revised, d, "declare", &Contract{Level: 7, Suit: 3}, before[2], before[3])
		if again.Stage != "defend" || again.Contract.Level != 7 || again.Turn != again.Defenders[0] || !again.View(d).CanRevise {
			t.Fatalf("%d players: second declaration failed", n)
		}
		out := step(t, again, d, "without-three", nil)
		if out.Stage != "round" || len(out.History) != 1 || len(out.Hands[d]) != 12 {
			t.Fatalf("%d players: without three after the declaration: stage %s", n, out.Stage)
		}

		// Once a defender has answered nothing can be taken back.
		answered := step(t, declared, declared.Defenders[0], "pass", nil)
		if answered.View(d).CanRevise {
			t.Fatalf("%d players: revise offered after a defender passed", n)
		}
		for _, action := range []string{"revise", "without-three"} {
			if _, err := Apply(answered, Command{ID: ID(), Seat: d, Revision: answered.Revision, Action: action}, nil); err == nil {
				t.Fatalf("%d players: %s accepted after a defender answered", n, action)
			}
		}
	}
}

// Without three is not offered on a bid above seven, so the declaration stays final there apart from "revise".
func TestReviseWithoutThreeOnlyOnSixAndSeven(t *testing.T) {
	s := auctionWinner(t, 3, DefaultRules(), Contract{Level: 8, Suit: 1})
	d := s.Declarer
	h := s.Hands[d]
	s = step(t, s, d, "declare", &Contract{Level: 8, Suit: 1}, h[0], h[1])
	v := s.View(d)
	if !v.CanRevise || v.ReviseThree {
		t.Fatalf("unexpected revise flags: %+v", v)
	}
	if _, err := Apply(s, Command{ID: ID(), Seat: d, Revision: s.Revision, Action: "without-three"}, nil); err == nil {
		t.Fatal("eight allowed to leave without three")
	}
}
