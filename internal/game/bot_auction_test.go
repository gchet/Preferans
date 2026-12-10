package game

import (
	"context"
	"math"
	"testing"
)

// The likelihood model behind the auction weights must fall with the level bid and rise
// with the strength of the hand, and it must sit at one half where the base bot's rule
// is exactly on the threshold.
func TestSimBidChanceFollowsLevelAndStrength(t *testing.T) {
	sigma := 1.0
	if got := simBidChance(simBidNeed, 6, sigma); math.Abs(got-0.5) > 1e-12 {
		t.Fatalf("chance at the level 6 threshold = %v, want 1/2", got)
	}
	if simBidChance(6.45, 7, sigma) >= simBidChance(6.45, 6, sigma) {
		t.Fatal("a higher level must be less likely for the same hand")
	}
	if simBidChance(7.45, 7, sigma) <= simBidChance(6.45, 7, sigma) {
		t.Fatal("a stronger hand must be more likely to bid the same level")
	}
}

// A deal in which the seat that bid holds a weak hand, or a seat that passed holds a
// strong one, is less plausible than a typical deal; with no sigma the auction says
// nothing and every deal counts the same.
func TestSimAuctionWeightFollowsTheCalls(t *testing.T) {
	// Aces and kings in spades: a strong hand for a spade contract.
	strong := simMask([]Card{7, 15, 23, 31, 6, 14, 22, 30, 5, 13})
	weak := simMask([]Card{0, 1, 2, 3, 8, 9, 10, 11, 16, 17})
	var hands [4]uint32
	hands[1], hands[2] = strong, weak
	bid := AuctionCall{Seat: 1, Action: "bid", Contract: &Contract{Level: 6, Suit: 0}}
	sigma := &SimOptions{BidSigma: 1}
	onBid := simAuctionWeight(sigma, hands, []AuctionCall{bid}, 0)
	hands[1], hands[2] = weak, strong
	offBid := simAuctionWeight(sigma, hands, []AuctionCall{bid}, 0)
	if !(onBid > offBid) {
		t.Fatalf("weight of a strong bidder %v is not above a weak one %v", onBid, offBid)
	}
	// The same hands, but the strong one passed: that is as unlikely as bidding with it.
	pass := AuctionCall{Seat: 2, Action: "pass"}
	hands[1], hands[2] = weak, strong
	strongPass := simAuctionWeight(sigma, hands, []AuctionCall{pass}, 0)
	hands[1], hands[2] = weak, weak
	weakPass := simAuctionWeight(sigma, hands, []AuctionCall{pass}, 0)
	if !(strongPass < weakPass) {
		t.Fatalf("a strong hand that passed weighs %v, a weak one %v", strongPass, weakPass)
	}
	// No sigma, no auction: no weighting at all.
	if got := simAuctionWeight(&SimOptions{}, hands, []AuctionCall{bid}, 0); got != 1 {
		t.Fatalf("weight without a sigma = %v, want 1", got)
	}
	if got := simAuctionWeight(&SimOptions{BidSigma: 1}, hands, nil, 0); got != 1 {
		t.Fatalf("weight without an auction = %v, want 1", got)
	}
	// Our own calls say nothing about the hands we cannot see.
	mine := AuctionCall{Seat: 0, Action: "bid", Contract: &Contract{Level: 7, Suit: 0}}
	if got := simAuctionWeight(&SimOptions{BidSigma: 1}, hands, []AuctionCall{mine}, 0); got != 1 {
		t.Fatalf("our own bid weighed the deal: %v", got)
	}
}

// Passing with a bid on the table is worth the defence of that contract, not zero, so the
// defence value must be finite and must be what the baseline uses when DefendSim is on.
func TestSimDefendValueNeedsABid(t *testing.T) {
	s, err := LabAuctionStart(3, LabDeckForSeed(1))
	if err != nil {
		t.Fatal(err)
	}
	opt := DefaultSimOptions()
	opt.Samples = 4
	v := s.View(LabFirstBidder(s))
	if _, ok := simDefendValue(context.Background(), &opt, v, s.Auction, 1); ok {
		t.Fatal("nobody has bid, the defence value should be unknown")
	}
}

func TestSimDefendValueOfABid(t *testing.T) {
	decided := 0
	for seed := int64(1); seed <= 12 && decided < 3; seed++ {
		s, err := LabAuctionStart(3, LabDeckForSeed(seed))
		if err != nil {
			t.Fatal(err)
		}
		seat := LabFirstBidder(s)
		command := BotCommand(s.View(seat))
		if command.Action != "bid" || command.Contract == nil {
			continue
		}
		command.Seat, command.ID, command.Revision = seat, ID(), s.Revision
		next, err := Apply(s, command, nil)
		if err != nil {
			t.Fatal(err)
		}
		if next.Actor() == seat {
			continue
		}
		situation, _ := next.BotChoices(next.Actor(), nil)
		opt := DefaultSimOptions()
		opt.Samples, opt.OwnWhist = 8, true
		value, ok := simDefendValue(context.Background(), &opt, situation.View, situation.Auction, seed)
		if !ok {
			t.Fatalf("deal %d: no defence value for a contract in the auction", seed)
		}
		if math.IsNaN(value) || math.IsInf(value, 0) || math.Abs(value) > 100 {
			t.Fatalf("deal %d: defence value %v is not a plausible result", seed, value)
		}
		opt.DefendSim, opt.OwnWhist = 1, true
		if got := simPassBaseline(context.Background(), &opt, situation.View, situation.Auction, seed); got != value {
			t.Fatalf("deal %d: baseline %v differs from the defence value %v", seed, got, value)
		}
		decided++
	}
	if decided == 0 {
		t.Fatal("no deal reached a bid to defend")
	}
}// With both weights on, a bid on the table must be priced as its defence: the deal can no
// longer end in pass-out, so the all-pass value is the wrong scenario even though it is set.
func TestSimPassBaselineDefendsABidBeforePassing(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		s, err := LabAuctionStart(3, LabDeckForSeed(seed))
		if err != nil {
			t.Fatal(err)
		}
		seat := LabFirstBidder(s)
		command := BotCommand(s.View(seat))
		if command.Action != "bid" || command.Contract == nil {
			continue
		}
		command.Seat, command.ID, command.Revision = seat, ID(), s.Revision
		next, err := Apply(s, command, nil)
		if err != nil {
			t.Fatal(err)
		}
		if next.Actor() == seat {
			continue
		}
		situation, _ := next.BotChoices(next.Actor(), nil)
		opt := DefaultSimOptions()
		opt.Samples = 8
		opt.PassSim, opt.DefendSim, opt.OwnWhist = 1, 1, true
		value, ok := simDefendValue(context.Background(), &opt, situation.View, situation.Auction, seed)
		if !ok {
			t.Fatalf("deal %d: no defence value for a contract in the auction", seed)
		}
		if got := simPassBaseline(context.Background(), &opt, situation.View, situation.Auction, seed); got != value {
			t.Fatalf("deal %d: baseline %v prices the all-pass deal instead of the defence %v", seed, got, value)
		}
		return
	}
	t.Fatal("no deal reached a bid to defend")
}
// A bot that passes on whists never scores from the defence, so the defence simulation must
// not price the pass then: the value stays PassValue and the deal is not priced twice.
func TestSimDefendValueIsInertWithoutOwnWhist(t *testing.T) {
	for seed := int64(1); seed <= 12; seed++ {
		s, err := LabAuctionStart(3, LabDeckForSeed(seed))
		if err != nil {
			t.Fatal(err)
		}
		seat := LabFirstBidder(s)
		command := BotCommand(s.View(seat))
		if command.Action != "bid" || command.Contract == nil {
			continue
		}
		command.Seat, command.ID, command.Revision = seat, ID(), s.Revision
		next, err := Apply(s, command, nil)
		if err != nil {
			t.Fatal(err)
		}
		if next.Actor() == seat {
			continue
		}
		situation, _ := next.BotChoices(next.Actor(), nil)
		opt := DefaultSimOptions()
		opt.Samples = 8
		opt.PassSim, opt.DefendSim = 1, 1
		if _, ok := simDefendValue(context.Background(), &opt, situation.View, situation.Auction, seed); ok {
			t.Fatal("a bot that passes on whists was given a whist value")
		}
		if got := simPassBaseline(context.Background(), &opt, situation.View, situation.Auction, seed); got != opt.PassValue {
			t.Fatalf("deal %d: pass %v, want the plain pass value %v", seed, got, opt.PassValue)
		}
		opt.OwnWhist = true
		if _, ok := simDefendValue(context.Background(), &opt, situation.View, situation.Auction, seed); !ok {
			t.Fatal("a whisting bot got no defence value")
		}
		return
	}
	t.Fatal("no deal reached a bid to defend")
}
