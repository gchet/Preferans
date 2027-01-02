package game

import (
	"context"
	"slices"
	"testing"
)

func TestBotPassesThenRewhists(t *testing.T) {
	for _, n := range []int{3, 4} {
		for _, secondChoice := range []string{"pass", "half", "whist"} {
			s := auctionWinner(t, n, DefaultRules(), Contract{Level: 7, Suit: 1})
			s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
			first, second := s.Defenders[0], s.Defenders[1]
			command := BotCommand(s.View(first))
			if command.Action != "pass" {
				t.Fatalf("initial defence: %s", command.Action)
			}
			var err error
			s, err = Apply(s, command, nil)
			if err != nil {
				t.Fatal(err)
			}
			s = step(t, s, second, secondChoice, nil)
			if secondChoice == "whist" {
				if s.Stage != "mode" || s.Actor() != second {
					t.Fatal("partner whist must stand")
				}
				continue
			}
			if s.Stage != "return" || s.Actor() != first {
				t.Fatal("missing first defender's return")
			}
			command = BotCommand(s.View(first))
			if command.Action != "whist" {
				t.Fatal("bot must rewhist")
			}
			s, err = Apply(s, command, nil)
			if err != nil {
				t.Fatal(err)
			}
			if s.Stage != "mode" || s.Controller != first || s.Defence[second] != 1 {
				t.Fatal("rewhist must control defence")
			}
			s = step(t, s, first, "open", nil)
			s.Turn = second
			if s.Actor() != first {
				t.Fatal("rewhister must control both open hands")
			}
		}
	}
}

func TestFirstDefenderMayKeepPassAfterTwoPasses(t *testing.T) {
	for _, n := range []int{3, 4} {
		for _, level := range []int{6, 7} {
			s := auctionWinner(t, n, DefaultRules(), Contract{Level: level, Suit: 1})
			s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
			s = step(t, s, s.Actor(), "pass", nil)
			s = step(t, s, s.Actor(), "pass", nil)
			if s.Stage != "return" || s.HalfSeat != -1 || !slices.Contains(s.View(s.Actor()).Actions, "whist") {
				t.Fatalf("first defender must be allowed to rewhist on %d", level)
			}
			s = step(t, s, s.Actor(), "pass", nil)
			if s.Stage != "round" {
				if n != 4 || s.Stage != "dealer-choice" {
					t.Fatal("confirmed pass must finish the deal or offer the four-player dealer choice")
				}
				s = step(t, s, s.Dealer, "dealer-skip", nil)
				if s.Stage != "round" {
					t.Fatal("dealer refusal must finish the deal")
				}
			}
		}
		for _, level := range []int{8, 9} {
			s := auctionWinner(t, n, DefaultRules(), Contract{Level: level, Suit: 1})
			s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
			s = step(t, s, s.Actor(), "pass", nil)
			s = step(t, s, s.Actor(), "pass", nil)
			if n == 4 {
				if s.Stage != "dealer-choice" || s.Actor() != s.Dealer {
					t.Fatalf("dealer must get a choice after both defenders pass on %d", level)
				}
				s = step(t, s, s.Dealer, "dealer-skip", nil)
			} else if s.Stage != "round" {
				t.Fatalf("first defender must not rewhist on %d; got stage %s", level, s.Stage)
			}
			if s.Stage != "round" {
				t.Fatalf("pass sequence must finish level %d; got stage %s", level, s.Stage)
			}
			if _, err := Apply(s, Command{ID: ID(), Seat: s.Defenders[0], Revision: s.Revision, Action: "whist"}, nil); err == nil {
				t.Fatalf("rewhist on %d was accepted after both passed", level)
			}
		}
	}
}

// After a whisting partner the second defender still decides by simulation: a strong hand
// may whist dark, while a high chance of setting the declarer is worth passing so that
// the partner becomes the single whister and can open the defence. SecondSet is the price
// of that coordination and must be able to change the answer on the same hand.
func TestSimWhistSecondDefenderBalances(t *testing.T) {
	card := func(suit, rank int) Card { return Card(suit*8 + rank) }
	strong := []Card{
		card(1, 7), card(1, 6), card(1, 5), card(1, 4), card(1, 3),
		card(0, 7), card(2, 7), card(3, 7), card(0, 6), card(2, 6),
	}
	weak := []Card{
		card(0, 0), card(0, 1), card(2, 0), card(2, 1), card(3, 0),
		card(3, 1), card(1, 0), card(1, 1), card(0, 2), card(2, 2),
	}
	view := func(hand []Card) View {
		s := auctionWinner(t, 4, DefaultRules(), Contract{Level: 6, Suit: 1})
		s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
		first, second := s.Defenders[0], s.Defenders[1]
		s = step(t, s, first, "whist", nil)
		v := s.View(second)
		v.Hand = hand
		v.Players[second].Cards = append([]Card{}, hand...)
		return v
	}
	decide := func(v View, set float64) string {
		opt := DefaultSimOptions()
		opt.OwnChoice, opt.NoHalfPass, opt.RetPass, opt.OwnRisk = true, true, true, 0
		opt.Samples, opt.Belief, opt.SecondSet = 100, 0.7, set
		cmd, ok := simWhist(context.Background(), &opt, v, 1)
		if !ok {
			t.Fatal("second defender decision was not simulated")
		}
		return cmd.Action
	}
	if got := decide(view(weak), 0); got != "pass" {
		t.Fatalf("weak hand must pass, got %s", got)
	}
	if got := decide(view(strong), 0); got != "whist" {
		t.Fatalf("strong hand must whist when coordination is not priced, got %s", got)
	}
	if got := decide(view(strong), 2); got != "pass" {
		t.Fatalf("high set probability must give way to the open defence, got %s", got)
	}
}

// The application path must keep both answers legal once the partner has whisted: the
// soft rule is not an unconditional pass, and a pass leaves the mode/option choice to the
// single whister.
func TestSimWhistSecondDefenderAfterPartnerWhist(t *testing.T) {
	seen := map[string]int{}
	for _, n := range []int{3, 4} {
		for _, level := range []int{6, 7, 8} {
			for seed := int64(1); seed <= 4; seed++ {
				s := auctionWinner(t, n, DefaultRules(), Contract{Level: level, Suit: 1})
				s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
				first, second := s.Defenders[0], s.Defenders[1]
				s = step(t, s, first, "whist", nil)
				if s.Stage != "defend" || s.Actor() != second {
					t.Fatalf("%d players, level %d: second defender must answer, stage %s", n, level, s.Stage)
				}
				situation, _ := s.BotChoices(second, nil)
				command, stats := SearchBotCommand(context.Background(), situation, SearchOptions{
					SimSamples: 100, OwnWhist: true, OwnChoice: true, Seed: seed,
				})
				if (command.Action != "pass" && command.Action != "whist") || stats.Samples == 0 {
					t.Fatalf("%d players, level %d: second defender after a whist: action %q, samples %d", n, level, command.Action, stats.Samples)
				}
				seen[command.Action]++
				next, err := Apply(s, command, nil)
				if err != nil {
					t.Fatalf("%d players, level %d: %s was rejected: %v", n, level, command.Action, err)
				}
				if command.Action == "pass" && (next.Actor() != first || next.Stage == "play") {
					t.Fatalf("%d players, level %d: pass must leave the choice to the first defender, got stage %s actor %d", n, level, next.Stage, next.Actor())
				}
			}
		}
	}
	if seen["pass"] == 0 || seen["whist"] == 0 {
		t.Fatalf("expected both answers across the tested deals, got %v", seen)
	}
}

func TestBotPassesToExistingWhister(t *testing.T) {
	for _, n := range []int{3, 4} {
		for _, human := range []bool{true, false} {
			s := auctionWinner(t, n, DefaultRules(), Contract{Level: 8, Suit: 1})
			c := BotCommand(s.View(s.Actor()))
			var err error
			s, err = Apply(s, c, nil)
			if err != nil {
				t.Fatal(err)
			}
			first, second := s.Defenders[0], s.Defenders[1]
			s.Players[first].Bot = !human
			s.Players[second].Bot = true
			if got := BotCommand(s.View(first)).Action; got != "pass" {
				t.Fatalf("first defender: %s", got)
			}
			s = step(t, s, first, "whist", nil)
			c = BotCommand(s.View(second))
			if c.Action != "pass" {
				t.Fatalf("second defender: %s", c.Action)
			}
			s, err = Apply(s, c, nil)
			if err != nil {
				t.Fatal(err)
			}
			if s.Open || s.Stage != "mode" || s.Actor() != first {
				t.Fatal("single whister must choose open or closed defence")
			}
			v := s.View(first)
			if len(v.Actions) != 2 || v.Actions[0] != "open" || v.Actions[1] != "closed" {
				t.Fatal("missing defence mode choice")
			}
			closed := step(t, s, first, "closed", nil)
			closed.Turn = second
			if closed.Stage != "play" || closed.Open || closed.Actor() != second || len(closed.View(first).Players[second].Cards) != 0 {
				t.Fatal("closed defence must leave the bot's hand private and controlled by the bot")
			}
			if got := BotCommand(v).Action; got != "open" {
				t.Fatal("bot whister must choose open defence")
			}
			s = step(t, s, first, "open", nil)
			if !s.Open || s.Stage != "play" || s.Controller != first {
				t.Fatal("single whister must control both hands after choosing open defence")
			}
			s.Turn = second
			if s.Actor() != first || len(s.View(first).PlayHand) != 10 {
				t.Fatal("passed hand is not controlled by whister")
			}
		}
	}
}
