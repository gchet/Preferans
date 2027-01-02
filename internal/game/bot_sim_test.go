package game

import (
	"context"
	"math"
	"testing"
	"time"
)

// Bidding and the discard chosen by simulation must be accepted by the engine as the
// application receives them: with their own ID, seat and revision. The app used to fall back
// to BotCommand on every simulated decision because the engine rejects a command without an
// ID, which silently kept the simulation out of the shipped game.
func TestSimBotCommandsAreLegal(t *testing.T) {
	simulated := 0
	for _, players := range []int{3, 4} {
		for seed := int64(1); seed <= 6; seed++ {
			s, err := New(players, 30)
			if err != nil {
				t.Fatal(err)
			}
			for i := range s.Players {
				s.Players[i].Ready = true
			}
			if err := s.deal(fixedDeck(seed)); err != nil {
				t.Fatal(err)
			}
			for step := 0; step < 600; step++ {
				switch s.Stage {
				case "auction", "contract", "discard", "defend", "option", "return", "mode", "play", "trick", "dealer-choice", "dealer-whist", "catch":
				default:
					step = 600
					continue
				}
				var command Command
				if s.Stage == "trick" {
					command = Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "collect"}
				} else {
					seat := s.Actor()
					v := s.View(seat)
					command = BotCommand(v)
					if v.Stage == "auction" || v.Stage == "discard" || v.Stage == "defend" {
						situation, _ := s.BotChoices(seat, nil)
						ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
						found, stats := SearchBotCommand(ctx, situation, SearchOptions{SimSamples: 8, OwnWhist: true, Seed: seed*1000 + int64(step)})
						cancel()
						if stats.Samples > 0 {
							simulated++
							if found.ID == "" || found.Seat != seat || found.Revision != s.Revision {
								t.Fatalf("%d players, seed %d, stage %s: simulated command is not appliable: %+v", players, seed, s.Stage, found)
							}
							command = found
						}
					}
				}
				next, err := Apply(s, command, nil)
				if err != nil {
					t.Fatalf("%d players, seed %d, stage %s, action %s: %v", players, seed, s.Stage, command.Action, err)
				}
				s = next
			}
		}
	}
	if simulated == 0 {
		t.Fatal("simulation never decided a bid or discard")
	}
}

// A cancelled context must fall back to the default bot instead of returning a
// half-evaluated decision.
func TestSimBotCommandHonoursCancellation(t *testing.T) {
	s, err := New(3, 30)
	if err != nil {
		t.Fatal(err)
	}
	for i := range s.Players {
		s.Players[i].Ready = true
	}
	if err := s.deal(fixedDeck(1)); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	situation, _ := s.BotChoices(s.Actor(), nil)
	if _, _, ok := SimBotCommand(ctx, situation, 1, 8); ok {
		t.Fatal("cancelled context still produced a simulated decision")
	}
}

// A declarer hand that is worth exactly what the bid says gets full weight; one
// that is off by two tricks gets exp(-2) with sigma 1; no belief means no weighting.
func TestSimBeliefWeight(t *testing.T) {
	hand := []Card{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
	contract := Contract{Level: 7, Suit: 0}
	estimate := handTricks(hand, contract.Suit)
	off := &SimOptions{Belief: 1}
	if got := simSimBelief(off, hand, contract); got != math.Exp(-math.Pow(estimate-7, 2)/2) {
		t.Fatalf("weight %v does not follow the gaussian around the level", got)
	}
	centred := &SimOptions{Belief: 1, BeliefShift: estimate - 7}
	if got := simSimBelief(centred, hand, contract); got != 1 {
		t.Fatalf("centred weight = %v, want 1", got)
	}
	shifted := &SimOptions{Belief: 1, BeliefShift: estimate - 7 + 2}
	if got := simSimBelief(shifted, hand, contract); math.Abs(got-math.Exp(-2)) > 1e-12 {
		t.Fatalf("shifted weight = %v, want exp(-2)", got)
	}
	if got := simSimBelief(&SimOptions{}, hand, contract); got != 1 {
		t.Fatalf("weight without belief = %v, want 1", got)
	}
}

func simSimBelief(opt *SimOptions, hand []Card, c Contract) float64 {
	return simBeliefWeight(opt, hand, c)
}

// The discard candidates were cut to the twelve best by handTricks before the simulation.
// On a hand with three low trumps the length bonus makes 6♦ look better than 6♣ for every
// discard, so the whole club suit was dropped: deal 69a5abd4 (round 6) declared 6♦ for
// three tricks while 6♣ takes six. The wider cut must let the simulation see 6♣.
func TestSimDiscardEvaluatesTheBestContract(t *testing.T) {
	s, err := New(3, 30)
	if err != nil {
		t.Fatal(err)
	}
	v := s.View(1)
	v.Stage = "discard"
	v.Seat, v.Dealer, v.Declarer = 1, 0, 1
	v.Hand = []Card{0, 1, 4, 8, 11, 14, 15, 18, 19, 20, 30, 31} // 7♠ 8♠ В♠ 7♣ 10♣ К♣ Т♣ 9♦ 10♦ В♦ К♥ Т♥
	v.Bid = &Contract{Level: 6, Suit: 0}
	v.Contracts = nil
	for _, c := range Contracts() {
		if !c.NoTalon && !c.Misere && c.Rank() >= v.Bid.Rank() {
			v.Contracts = append(v.Contracts, c)
		}
	}
	opt := DefaultSimOptions()
	ranking, ok := simDiscardRanking(context.Background(), &opt, v, 1)
	if !ok || len(ranking) == 0 {
		t.Fatal("no discard ranking")
	}
	if best := ranking[0]; best.Contract.Level != 6 || best.Contract.Suit != 1 {
		t.Fatalf("best contract %+v (value %.2f), want 6♣", best.Contract, best.Value)
	}
}

// A hand with four aces and four kings is worth a bid, however pessimistic the estimate of
// the contract is: passing it into an all-pass deal costs several points (the lab found the
// bot passed such hands).
func TestSimBotCommandBidsAStrongHand(t *testing.T) {
	// aces are rank 7 of each suit, then kings (6) and queens (5)
	hand := []Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13}
	s, err := LabAuctionStart(3, LabDeckWithHand(hand, 1))
	if err != nil {
		t.Fatal(err)
	}
	seat := LabFirstBidder(s)
	situation, _ := s.BotChoices(seat, nil)
	command, samples, ok := SimBotCommand(context.Background(), situation, 1, 30)
	if !ok || samples == 0 || command.Action != "bid" || command.Contract == nil {
		t.Fatalf("a hand of four aces and four kings did not bid: %+v (ok %v)", command, ok)
	}
}

// Passing with a hand of aces and kings is worth much less than passing with a hand of
// sevens and eights, because the all-pass deal that follows takes tricks from the former.
func TestSimPassValueFallsWithStrength(t *testing.T) {
	value := func(hand []Card) float64 {
		s, err := LabAuctionStart(3, LabDeckWithHand(hand, 1))
		if err != nil {
			t.Fatal(err)
		}
		opt := DefaultSimOptions()
		opt.PassSim = 1
		opt.Samples = 200
		// every later bidder is assumed to pass, so that the value is the raspasy itself
		opt.PassSimShift = 100
		v, ok := simPassValue(context.Background(), &opt, s.View(LabFirstBidder(s)), 3)
		if !ok {
			t.Fatal("no pass value for the first bidder")
		}
		return v
	}
	strong := value([]Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13})
	weak := value([]Card{0, 1, 8, 9, 16, 17, 24, 25, 2, 10})
	t.Logf("raspasy value: strong %.2f, weak %.2f", strong, weak)
	if strong >= weak {
		t.Fatalf("raspasy value of the strong hand %.2f is not below that of the weak hand %.2f", strong, weak)
	}
	if strong > -1 {
		t.Fatalf("four aces and four kings should lose points in raspasy, got %.2f", strong)
	}
}
