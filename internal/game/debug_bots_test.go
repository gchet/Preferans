package game

import (
	"context"
	"testing"
)

func TestDebugBotAuctionModes(t *testing.T) {
	for _, n := range []int{3, 4} {
		for _, mode := range []string{"pass", "misere"} {
			for dealer := 0; dealer < n; dealer++ {
				s := testState(t, n)
				s.Players[0].Ready = false
				for i := 1; i < n; i++ {
					s.Players[i].Bot = true
				}
				cmd := Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "debug-bots", DebugBots: mode}
				var err error
				s, err = Apply(s, cmd, nil)
				if err != nil {
					t.Fatal(err)
				}
				s = s.Clone()
				s.Dealer = dealer
				s.Players[0].Ready = true
				if s.View(0).DebugBots != mode {
					t.Fatal("mode not saved/shared")
				}
				s = step(t, s, 0, "start", nil)
				for s.Stage == "auction" {
					c := BotCommand(s.View(s.Actor()))
					if !s.Players[s.Actor()].Bot {
						c = Command{ID: ID(), Seat: s.Actor(), Revision: s.Revision, Action: "pass"}
					}
					s, err = Apply(s, c, nil)
					if err != nil {
						t.Fatal(err)
					}
				}
				if mode == "pass" && !s.AllPass {
					t.Fatal("bots did not pass")
				}
				if mode == "misere" && (s.Bid == nil || !s.Bid.Misere || !s.Players[s.Declarer].Bot || (n == 4 && s.Declarer == s.Dealer)) {
					t.Fatal("bot misere not declared")
				}
			}
		}
	}
}

func TestDebugModeOnlyHostBeforeReady(t *testing.T) {
	s := testState(t, 3)
	c := Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "debug-bots", DebugBots: "pass"}
	if _, err := Apply(s, c, nil); err == nil {
		t.Fatal("ready host changed mode")
	}
	s.Players[0].Ready = false
	c.Seat = 1
	if _, err := Apply(s, c, nil); err == nil {
		t.Fatal("guest changed mode")
	}
	c.Seat = 0
	c.DebugBots = "bad"
	if _, err := Apply(s, c, nil); err == nil {
		t.Fatal("invalid mode")
	}
}

// The debug preset the host set for the bots belongs to the rule bot: the search must not
// bid over it with the simulation, and its commands must apply (the preset used to be
// honoured only because every simulated command was rejected).
func TestSearchBotCommandHonoursDebugPreset(t *testing.T) {
	ctx := context.Background()
	for _, mode := range []string{"pass", "misere"} {
		s := testState(t, 4)
		s.Players[0].Ready = false
		for i := 1; i < 4; i++ {
			s.Players[i].Bot = true
		}
		c := Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "debug-bots", DebugBots: mode}
		var err error
		if s, err = Apply(s, c, nil); err != nil {
			t.Fatal(err)
		}
		s.Players[0].Ready = true
		s = step(t, s, 0, "start", nil)
		chosen := -1
		for offset := 1; offset <= 4 && chosen < 0; offset++ {
			seat := (s.Dealer + offset) % 4
			if s.Players[seat].Bot && !(len(s.Players) == 4 && seat == s.Dealer) {
				chosen = seat
			}
		}
		for s.Stage == "auction" {
			seat := s.Actor()
			if !s.Players[seat].Bot {
				// The host does not take the preset; pass as the human would.
				if s, err = Apply(s, Command{ID: ID(), Seat: seat, Revision: s.Revision, Action: "pass"}, nil); err != nil {
					t.Fatal(err)
				}
				continue
			}
			situation, _ := s.BotChoices(seat, nil)
			cmd, stats := SearchBotCommand(ctx, situation, SearchOptions{SimSamples: 8, OwnWhist: true, Seed: 11})
			if stats.Samples != 0 {
				t.Fatalf("%s: simulation ran under the debug preset", mode)
			}
			switch {
			case mode == "pass" && cmd.Action != "pass":
				t.Fatalf("pass preset overridden by %q", cmd.Action)
			case mode == "misere" && seat == chosen && (cmd.Action != "bid" || cmd.Contract == nil || !cmd.Contract.Misere):
				t.Fatalf("misere preset overridden by %+v", cmd)
			case mode == "misere" && seat != chosen && cmd.Action != "pass":
				t.Fatalf("other bot bid %q under the misere preset", cmd.Action)
			}
			if s, err = Apply(s, cmd, nil); err != nil {
				t.Fatalf("%s preset command %+v: %v", mode, cmd, err)
			}
		}
		if mode == "misere" && (s.Bid == nil || !s.Bid.Misere) {
			t.Fatal("misere preset did not reach the auction")
		}
	}
}
