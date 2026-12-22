package game

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"
)

func recordCommand(t *testing.T, rec *DealRecord, s *State, c Command, info DealEventInfo) *State {
	t.Helper()
	next, err := Apply(s, c, nil)
	if err != nil {
		t.Fatalf("%s round=%d stage=%s turn=%d: %v", c.Action, s.Round, s.Stage, s.Turn, err)
	}
	rec.AddEvent(s, c, info)
	return next
}

func recordBotDeal(t *testing.T, n int, seed int64, setup func(*State), choose func(*State) (Command, bool)) (*DealRecord, *State) {
	t.Helper()
	s := testState(t, n)
	s.Target = 30
	if setup != nil {
		setup(s)
	}
	if err := s.deal(fixedDeck(seed)); err != nil {
		t.Fatal(err)
	}
	rec := NewDealRecord(s)
	for step := 0; step < 4000; step++ {
		if s.Stage == "round" || s.Stage == "finished" {
			rec.Finalize(s)
			return rec, s
		}
		if s.Stage == "trick" {
			s = recordCommand(t, rec, s, Command{ID: ID(), Seat: 0, Revision: s.Revision, Action: "collect"}, DealEventInfo{})
			continue
		}
		var c Command
		var ok bool
		if choose != nil {
			c, ok = choose(s)
		}
		if !ok {
			c = BotCommand(s.View(s.Actor()))
		}
		if c.ID == "" {
			c.ID = ID()
		}
		if c.Revision == 0 {
			c.Revision = s.Revision
		}
		s = recordCommand(t, rec, s, c, DealEventInfo{Source: SourceLocalBot})
	}
	t.Fatal("deal did not reach a scoring stage")
	return nil, nil
}

func normalizedDealState(s *State) *State {
	c := s.Clone()
	c.Revision = 0
	c.Applied = nil
	c.FinishedAt = 0
	c.StartedAt = 0
	c.Deadline = 0
	c.ManualPaused = false
	c.PausedAt = 0
	c.PauseSeconds = 0
	return c
}

func assertSameDealState(t *testing.T, got, want *State) {
	t.Helper()
	if !reflect.DeepEqual(normalizedDealState(got), normalizedDealState(want)) {
		a, _ := json.Marshal(normalizedDealState(got))
		b, _ := json.Marshal(normalizedDealState(want))
		t.Fatalf("replayed state differs\n got: %s\nwant: %s", a, b)
	}
}

func TestDealReplayMatchesRecordedBotPlay(t *testing.T) {
	for _, n := range []int{3, 4} {
		for seed := int64(0); seed < 4; seed++ {
			rec, final := recordBotDeal(t, n, seed, nil, nil)
			if !rec.Complete || len(rec.Events) == 0 {
				t.Fatalf("n=%d seed=%d: empty or incomplete record", n, seed)
			}
			got, err := Replay(rec)
			if err != nil {
				t.Fatalf("n=%d seed=%d: %v", n, seed, err)
			}
			assertSameDealState(t, got, final)
			if got.Stage != rec.FinalStage {
				t.Fatalf("n=%d seed=%d: stage %s, final %s", n, seed, got.Stage, rec.FinalStage)
			}
		}
	}
}

func TestDealReplayAllPass(t *testing.T) {
	for _, n := range []int{3, 4} {
		rec, final := recordBotDeal(t, n, 11, nil, func(s *State) (Command, bool) {
			if s.Stage == "auction" {
				return Command{Seat: s.Actor(), Action: "pass"}, true
			}
			return Command{}, false
		})
		if !final.AllPass {
			t.Fatal("deal was not an all-pass")
		}
		got, err := Replay(rec)
		if err != nil {
			t.Fatal(err)
		}
		assertSameDealState(t, got, final)
	}
}

func TestDealReplayMisere(t *testing.T) {
	for _, n := range []int{3, 4} {
		rec, final := recordBotDeal(t, n, 17, nil, func(s *State) (Command, bool) {
			if s.Stage != "auction" {
				return Command{}, false
			}
			if s.Actor() == s.Active()[0] && s.Bid == nil {
				return Command{Seat: s.Actor(), Action: "bid", Contract: &Contract{Misere: true, Suit: 4}}, true
			}
			return Command{Seat: s.Actor(), Action: "pass"}, true
		})
		if final.Contract == nil || !final.Contract.Misere {
			t.Fatal("deal was not a misere")
		}
		got, err := Replay(rec)
		if err != nil {
			t.Fatal(err)
		}
		assertSameDealState(t, got, final)
	}
}

func TestDealReplayFourPlayerShownTalon(t *testing.T) {
	rec, final := recordBotDeal(t, 4, 23, nil, func(s *State) (Command, bool) {
		switch s.Stage {
		case "auction":
			if s.Actor() == s.Active()[0] && s.Bid == nil {
				return Command{Seat: s.Actor(), Action: "bid", Contract: &Contract{Level: 8, Suit: 1}}, true
			}
			return Command{Seat: s.Actor(), Action: "pass"}, true
		case "discard":
			if !s.TalonShown {
				return Command{Seat: s.Declarer, Action: "show-talon"}, true
			}
			return Command{Seat: s.Declarer, Action: "declare", Contract: s.Bid, Cards: append([]Card{}, s.Hands[s.Declarer][:2]...)}, true
		}
		return Command{}, false
	})
	if !final.TalonShown {
		t.Fatal("talon was not shown")
	}
	if len(final.Discard) != 2 || final.Discard[0] != final.Talon[0] || final.Discard[1] != final.Talon[1] {
		t.Fatal("thrown talon was not the discard")
	}
	declare := -1
	for i, ev := range rec.Events {
		if ev.Action == "declare" {
			declare = i
		}
	}
	if declare < 0 || rec.Events[declare].TalonShown == nil || !*rec.Events[declare].TalonShown {
		t.Fatalf("declare event did not remember shown talon: %+v", rec.Events)
	}
	got, err := Replay(rec)
	if err != nil {
		t.Fatal(err)
	}
	assertSameDealState(t, got, final)
	if got.Discard[0] != got.Talon[0] || got.Discard[1] != got.Talon[1] {
		t.Fatal("replay discarded the wrong cards")
	}
}

func TestDealReplayTimeLimitFinishes(t *testing.T) {
	rules := DefaultRules()
	rules.EndCondition = "time"
	rules.Minutes = 1
	rec, final := recordBotDeal(t, 3, 31, func(s *State) {
		s.Rules = &rules
		s.Deadline = time.Now().Unix() - 1
	}, nil)
	if final.Stage != "finished" || rec.FinalStage != "finished" {
		t.Fatalf("time-limited deal did not finish: %s / %s", final.Stage, rec.FinalStage)
	}
	got, err := Replay(rec)
	if err != nil {
		t.Fatal(err)
	}
	if got.Stage != "finished" {
		t.Fatalf("replay stage %s", got.Stage)
	}
	assertSameDealState(t, got, final)
}

func TestDealServiceActionsAreNotRecorded(t *testing.T) {
	s := testState(t, 4)
	if err := s.deal(fixedDeck(3)); err != nil {
		t.Fatal(err)
	}
	rec := NewDealRecord(s)
	for _, action := range []string{"pause", "resume-play", "teeth", "debug-bots", "rules", "ready", "start", "next", "expire", "show-talon", "collect"} {
		if rec.AddEvent(s, Command{ID: ID(), Seat: s.Actor(), Revision: s.Revision, Action: action}, DealEventInfo{}) {
			t.Fatalf("service action %q was recorded", action)
		}
	}
	if len(rec.Events) != 0 {
		t.Fatal("service actions reached the journal")
	}
}

func TestDealEventIDsAndSources(t *testing.T) {
	s := testState(t, 4)
	if err := s.deal(fixedDeck(4)); err != nil {
		t.Fatal(err)
	}
	rec := NewDealRecord(s)
	first := Command{ID: "fixed", Seat: s.Actor(), Revision: s.Revision, Action: "pass"}
	if !rec.AddEvent(s, first, DealEventInfo{}) {
		t.Fatal("pass was not recorded")
	}
	second := first
	if !rec.AddEvent(s, second, DealEventInfo{Source: SourceAIModel, Model: "model", Why: "why"}) {
		t.Fatal("second pass was not recorded")
	}
	if rec.Events[0].ID != "fixed" || rec.Events[1].ID == "" || rec.Events[1].ID == "fixed" {
		t.Fatalf("command IDs were not made unique: %+v", rec.Events)
	}
	if rec.Events[0].Source != SourceHuman || rec.Events[1].Source != SourceAIModel || rec.Events[1].Model != "model" || rec.Events[1].Why != "why" {
		t.Fatalf("event source was lost: %+v", rec.Events)
	}
	stats := &SearchStats{Samples: 12, Nodes: 345, Elapsed: 7 * time.Millisecond}
	rec.AddEvent(s, Command{ID: ID(), Seat: s.Actor(), Revision: s.Revision, Action: "pass"}, DealEventInfo{Source: SourceLocalBot, Search: stats})
	if ev := rec.Events[2]; ev.Search == nil || ev.Search.Samples != 12 || ev.Search.Nodes != 345 || ev.Search.ElapsedMs != 7 {
		t.Fatalf("search stats were lost: %+v", ev)
	}
}

func TestDealExportJSONL(t *testing.T) {
	rec, _ := recordBotDeal(t, 4, 5, nil, nil)
	var buf bytes.Buffer
	if err := rec.ExportJSONL(&buf); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(buf.String(), "\n"), "\n")
	if len(lines) != len(rec.Events) {
		t.Fatalf("got %d lines for %d events", len(lines), len(rec.Events))
	}
	for i, line := range lines {
		var sample DealSample
		if err := json.Unmarshal([]byte(line), &sample); err != nil {
			t.Fatal(err)
		}
		if sample.Deal != rec.ID || sample.Index != i || sample.Event.ID != rec.Events[i].ID {
			t.Fatalf("sample %d does not match the journal", i)
		}
		if sample.State == nil || sample.State.Stage == "" {
			t.Fatalf("sample %d has no position", i)
		}
		if rec.Ledger != nil && sample.Outcome == nil {
			t.Fatalf("sample %d lost the deal outcome", i)
		}
	}
}

func TestDealReplayRejectsDamagedRecords(t *testing.T) {
	if _, err := Replay(nil); err == nil {
		t.Fatal("nil record replayed")
	}
	if _, err := Replay(&DealRecord{}); err == nil {
		t.Fatal("record without a start state replayed")
	}
	s := testState(t, 3)
	if err := s.deal(fixedDeck(1)); err != nil {
		t.Fatal(err)
	}
	rec := NewDealRecord(s)
	rec.Events = []DealEvent{{ID: ID(), Seat: 0, Action: "play", Cards: []Card{0}}}
	if _, err := Replay(rec); err == nil {
		t.Fatal("illegal event replayed")
	}
}

func TestWalkReviewShowsCompletedTrickPositions(t *testing.T) {
	rec, final := recordBotDeal(t, 3, 7, nil, nil)
	events, tricks, lastEvent := 0, 0, -1
	_, err := WalkReview(rec, func(eventIndex int, s *State, afterTrick bool) error {
		if afterTrick {
			if eventIndex != lastEvent || s.Stage != "trick" || len(s.Trick) < 3 || s.Taken[s.Winner] == 0 {
				t.Fatalf("trick position event %d: stage=%s trick=%d winner=%d last=%d", eventIndex, s.Stage, len(s.Trick), s.Winner, lastEvent)
			}
			tricks++
			return nil
		}
		if eventIndex == len(rec.Events) {
			if s.Stage != final.Stage || s.Stage != "round" {
				t.Fatalf("final position stage %s, want %s", s.Stage, final.Stage)
			}
			return nil
		}
		if s.Stage == "trick" || eventIndex != events {
			t.Fatalf("event position %d: stage=%s events=%d", eventIndex, s.Stage, events)
		}
		events++
		lastEvent = eventIndex
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if events != len(rec.Events) || tricks == 0 {
		t.Fatalf("walked %d events and %d tricks, want %d events", events, tricks, len(rec.Events))
	}
	// WalkReplay keeps its event-only contract for training and evaluation.
	plain := 0
	_, err = WalkReplay(rec, func(step int, s *State) error {
		if s.Stage == "trick" {
			t.Fatalf("WalkReplay returned an uncollected trick at step %d", step)
		}
		plain++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if plain != len(rec.Events)+1 {
		t.Fatalf("WalkReplay returned %d positions, want %d", plain, len(rec.Events)+1)
	}
}

func TestWalkReviewClaimKeepsHandsBeforeFinal(t *testing.T) {
	rec, final := recordBotDeal(t, 3, 0, nil, func(s *State) (Command, bool) {
		if s.Stage == "auction" {
			var misere *Contract
			for _, c := range Contracts() {
				if c.Misere && !c.NoTalon {
					cc := c
					misere = &cc
					break
				}
			}
			if misere != nil && (s.Bid == nil || !s.Bid.Misere) && s.Actor() == s.Turn && !s.Spoken[s.Turn] {
				return Command{Seat: s.Turn, Action: "bid", Contract: misere}, true
			}
			if s.Bid != nil && s.Bid.Misere {
				return Command{Seat: s.Turn, Action: "pass"}, true
			}
		}
		if s.Stage == "discard" && s.Actor() == s.Declarer {
			return Command{Seat: s.Declarer, Action: "declare", Contract: s.Bid, Cards: append([]Card(nil), s.Hands[s.Declarer][:2]...)}, true
		}
		if s.Stage == "play" && s.Claim == nil && s.canClaim() && s.TrickNo >= 2 && s.Turn == s.Declarer {
			return Command{Seat: s.Turn, Action: "claim", Tricks: 1}, true
		}
		if s.Stage == "play" && s.Claim != nil {
			return Command{Seat: s.Actor(), Action: "accept-claim"}, true
		}
		return Command{}, false
	})
	claimIndex := -1
	for i, ev := range rec.Events {
		if ev.Action == "claim" {
			claimIndex = i
		}
	}
	if claimIndex < 0 {
		t.Fatal("test deal has no claim")
	}
	type position struct {
		afterTrick bool
		action     string
		stage      string
		cards      int
	}
	var positions []position
	_, err := WalkReview(rec, func(eventIndex int, s *State, afterTrick bool) error {
		cards := 0
		for _, h := range s.Hands {
			cards += len(h)
		}
		action := ""
		if eventIndex < len(rec.Events) {
			action = rec.Events[eventIndex].Action
		}
		positions = append(positions, position{afterTrick, action, s.Stage, cards})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) < 3 {
		t.Fatalf("walked only %d positions", len(positions))
	}
	beforeFinal := positions[len(positions)-2]
	if beforeFinal.afterTrick || beforeFinal.action != "accept-claim" || beforeFinal.stage != "play" || beforeFinal.cards == 0 {
		t.Fatalf("position before final after claim: %+v", beforeFinal)
	}
	if last := positions[len(positions)-1]; last.afterTrick || last.stage != final.Stage || last.stage != "round" {
		t.Fatalf("final position after claim: %+v, want %s", last, final.Stage)
	}
}
