package game

import "testing"

func TestStepBidTakesLowestFreeOrdinaryContract(t *testing.T) {
	all := Contracts()
	above := func(floor Contract) []Contract {
		var out []Contract
		for _, c := range all {
			if c.Rank() > floor.Rank() {
				out = append(out, c)
			}
		}
		return out
	}
	for _, tc := range []struct {
		name    string
		allowed []Contract
		wanted  Contract
		want    Contract
	}{
		{"first bid starts with spades", all, Contract{Level: 6, Suit: 2}, Contract{Level: 6, Suit: 0}},
		{"after spades clubs come next", above(Contract{Level: 6, Suit: 0}), Contract{Level: 6, Suit: 3}, Contract{Level: 6, Suit: 1}},
		{"after clubs diamonds come next", above(Contract{Level: 6, Suit: 1}), Contract{Level: 7, Suit: 4}, Contract{Level: 6, Suit: 2}},
		{"the wanted contract is bid when it is the lowest", above(Contract{Level: 6, Suit: 1}), Contract{Level: 6, Suit: 2}, Contract{Level: 6, Suit: 2}},
		{"here is the lowest when it is allowed", append([]Contract{{Level: 6, Suit: 1}}, above(Contract{Level: 6, Suit: 1})...), Contract{Level: 7, Suit: 0}, Contract{Level: 6, Suit: 1}},
		{"after a high bid the next free contract", above(Contract{Level: 7, Suit: 2}), Contract{Level: 8, Suit: 0}, Contract{Level: 7, Suit: 3}},
		{"misere is named as it is", all, Contract{Misere: true, Suit: 4}, Contract{Misere: true, Suit: 4}},
		{"no-talon contracts are named as they are", all, Contract{Level: 9, Suit: -1, NoTalon: true}, Contract{Level: 9, Suit: -1, NoTalon: true}},
	} {
		if got := stepBid(tc.allowed, tc.wanted); got != tc.want {
			t.Errorf("%s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}
}

// A strong diamond hand still opens with the youngest suit and climbs one step at a time.
func TestBotBidClimbsFromYoungestSuit(t *testing.T) {
	hand := []Card{16 + 7, 16 + 6, 16 + 5, 16 + 4, 16 + 3, 24 + 7, 24 + 6, 7, 8 + 7, 8 + 6}
	all := Contracts()
	v := View{Stage: "auction", Hand: hand, Contracts: all}
	c := botBid(v, Command{})
	if c.Action != "bid" || c.Contract == nil || *c.Contract != (Contract{Level: 6, Suit: 0}) {
		t.Fatalf("first bid: %+v %+v", c, c.Contract)
	}
	var rest []Contract
	for _, b := range all {
		if b.Rank() > (Contract{Level: 6, Suit: 0}).Rank() {
			rest = append(rest, b)
		}
	}
	v.Contracts = rest
	c = botBid(v, Command{})
	if c.Action != "bid" || c.Contract == nil || *c.Contract != (Contract{Level: 6, Suit: 1}) {
		t.Fatalf("second bid: %+v %+v", c, c.Contract)
	}
}
