package game

import (
	"context"
	"testing"
	"time"
)

// The half whist ("own") and the first defender's return after it are decided by the
// simulation only when SearchOptions.OwnChoice is set; every command it returns must be one
// the engine accepts, with its own ID, seat and revision, and without the option the bot never
// takes the half.
func TestOwnChoiceDecisionsAreLegal(t *testing.T) {
	decide := func(s *State, seat int, own bool, seed int64) (Command, SearchStats) {
		situation, _ := s.BotChoices(seat, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return SearchBotCommand(ctx, situation, SearchOptions{SimSamples: 8, OwnWhist: true, OwnChoice: own, Seed: seed})
	}
	halves, returns := 0, 0
	for _, n := range []int{3, 4} {
		for _, level := range []int{6, 7} {
			for seed := int64(1); seed <= 8; seed++ {
				s := auctionWinner(t, n, DefaultRules(), Contract{Level: level, Suit: 1})
				s = step(t, s, s.Actor(), "declare", s.Bid, s.Hands[s.Actor()][0], s.Hands[s.Actor()][1])
				first, second := s.Defenders[0], s.Defenders[1]
				s = step(t, s, first, "pass", nil)
				if s.Stage != "defend" || s.Actor() != second {
					t.Fatalf("%d players, level %d: second defender must answer, stage %s", n, level, s.Stage)
				}
				if command, _ := decide(s, second, false, seed); command.Action == "half" {
					t.Fatalf("%d players, level %d: the half whist was taken without OwnChoice", n, level)
				}
				command, stats := decide(s, second, true, seed)
				if stats.Samples == 0 || command.ID == "" || command.Seat != second || command.Revision != s.Revision {
					t.Fatalf("%d players, level %d: second defender's decision is not simulated or not appliable: %+v", n, level, command)
				}
				next, err := Apply(s, command, nil)
				if err != nil {
					t.Fatalf("%d players, level %d: %s was rejected: %v", n, level, command.Action, err)
				}
				if command.Action != "half" {
					continue
				}
				halves++
				if next.Stage != "return" || next.Actor() != first {
					t.Fatalf("%d players, level %d: after the half the first defender must answer, stage %s", n, level, next.Stage)
				}
				back, stats := decide(next, first, true, seed)
				if stats.Samples == 0 || back.ID == "" || back.Seat != first || back.Revision != next.Revision {
					t.Fatalf("%d players, level %d: first defender's return is not simulated or not appliable: %+v", n, level, back)
				}
				if back.Action != "pass" && back.Action != "whist" {
					t.Fatalf("%d players, level %d: return answered %q", n, level, back.Action)
				}
				if _, err := Apply(next, back, nil); err != nil {
					t.Fatalf("%d players, level %d: return %s was rejected: %v", n, level, back.Action, err)
				}
				returns++
			}
		}
	}
	t.Logf("half whists taken: %d, returns decided: %d", halves, returns)
}
